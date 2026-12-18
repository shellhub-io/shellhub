import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { fireEvent } from "@testing-library/react";
import { setTags } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import { useAuthStore } from "@/stores/authStore";
import TagsPopover from "../TagsPopover";

const mockAddTag = vi.fn();
const mockRemoveTag = vi.fn();

function renderPopover(
  overrides: {
    uid?: string;
    tags?: string[];
    values?: Record<string, string>;
    onFilterTag?: () => void;
    onFilterValue?: () => void;
    editLabel?: string;
  } = {},
) {
  return render(
    <TagsPopover
      uid={overrides.uid ?? "entity-1"}
      tags={overrides.tags ?? []}
      values={overrides.values}
      addTag={mockAddTag}
      removeTag={mockRemoveTag}
      onFilterTag={overrides.onFilterTag ?? vi.fn()}
      onFilterValue={overrides.onFilterValue}
      {...(overrides.editLabel ? { editLabel: overrides.editLabel } : {})}
    />,
    { wrapper: createTestWrapper() },
  );
}

async function openPopover() {
  await userEvent.click(screen.getByRole("button", { name: /manage tags/i }));
  return screen.getByRole("dialog", { name: /manage tags/i });
}

function tagInput() {
  return screen.getByRole("textbox", { name: /search or create tag/i });
}

async function addProductionViaSuggestion() {
  await openPopover();
  await userEvent.type(tagInput(), "prod");
  await userEvent.click(
    await screen.findByRole("button", { name: /^production$/i }),
  );
}

async function removeAlpha() {
  const dialog = await openPopover();
  await userEvent.click(
    within(dialog).getByRole("button", { name: /remove tag alpha/i }),
  );
}

describe("TagsPopover", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    setTags([]);
    useAuthStore.setState({ role: "owner" });
  });

  describe("tag chip rendering", () => {
    it("calls onFilterTag with the tag name when a chip is clicked", async () => {
      const onFilterTag = vi.fn();
      renderPopover({ tags: ["alpha"], onFilterTag });

      await userEvent.click(screen.getByRole("button", { name: /^alpha$/i }));

      expect(onFilterTag).toHaveBeenCalledWith("alpha");
    });

    it("shows plain tags as chips and leaves tags with a value out of the row", () => {
      renderPopover({
        tags: ["alpha", "serial"],
        values: { serial: "ABC123" },
      });

      expect(
        screen.getByRole("button", { name: /^alpha$/i }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: /^serial$/i }),
      ).not.toBeInTheDocument();
      expect(screen.queryByText("ABC123")).not.toBeInTheDocument();
    });

    it("shows a tag named like an object property as a chip", () => {
      renderPopover({ tags: ["constructor"] });

      expect(
        screen.getByRole("button", { name: /^constructor$/i }),
      ).toBeInTheDocument();
    });

    it("shows three chips and counts the rest on +N", () => {
      renderPopover({
        tags: ["alpha", "beta", "gamma", "delta", "serial"],
        values: { serial: "ABC123" },
      });

      expect(
        screen.getByRole("button", { name: /^gamma$/i }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: /^delta$/i }),
      ).not.toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: "Show all 5 tags" }),
      ).toHaveTextContent("+2");
    });

    it("lists every tag and value behind +N, and filters by a value picked there", async () => {
      const onFilterValue = vi.fn();
      renderPopover({
        tags: ["alpha", "serial"],
        values: { serial: "ABC123" },
        onFilterValue,
      });

      await userEvent.click(
        screen.getByRole("button", { name: "Show all 2 tags" }),
      );
      const list = screen.getByRole("dialog", { name: "All tags" });
      expect(
        within(list).getByRole("button", { name: /^alpha$/i }),
      ).toBeInTheDocument();
      await userEvent.click(
        within(list).getByRole("button", { name: "Filter by serial = ABC123" }),
      );

      expect(onFilterValue).toHaveBeenCalledWith("serial", "ABC123");
    });

    it("shows 'No tags' text when there are no tags", () => {
      renderPopover({ tags: [] });
      expect(screen.getByText("No tags")).toBeInTheDocument();
    });
  });

  describe("edit button visibility", () => {
    it("hides the edit button when user lacks tag:edit permission", () => {
      useAuthStore.setState({ role: "observer" });
      renderPopover();

      expect(
        screen.queryByRole("button", { name: /manage tags/i }),
      ).not.toBeInTheDocument();
    });

    it("uses a custom editLabel when provided", () => {
      renderPopover({ editLabel: "Manage container tags" });

      expect(
        screen.getByRole("button", { name: /manage container tags/i }),
      ).toBeInTheDocument();
    });
  });

  it("closes the popover on Escape key", async () => {
    renderPopover();

    await openPopover();
    fireEvent.keyDown(document, { key: "Escape" });

    await waitFor(() => {
      expect(
        screen.queryByRole("dialog", { name: /manage tags/i }),
      ).not.toBeInTheDocument();
    });
  });

  it("adds a fourth tag", async () => {
    mockAddTag.mockResolvedValue(undefined);
    setTags(["production"]);
    renderPopover({ tags: ["alpha", "beta", "gamma"] });

    await addProductionViaSuggestion();

    await waitFor(() => {
      expect(mockAddTag).toHaveBeenCalledWith({
        path: { uid: "entity-1", name: "production" },
      });
    });
  });

  it("calls addTag when a suggestion is clicked", async () => {
    mockAddTag.mockResolvedValue(undefined);
    setTags(["production"]);
    renderPopover({ tags: [] });

    await addProductionViaSuggestion();

    await waitFor(() => {
      expect(mockAddTag).toHaveBeenCalledWith({
        path: { uid: "entity-1", name: "production" },
      });
    });
  });

  it("calls addTag for an existing tag named longer than a new tag may be", async () => {
    mockAddTag.mockResolvedValue(undefined);
    const longName = "l".repeat(70);
    setTags([longName]);
    renderPopover({ tags: [] });

    await openPopover();
    await userEvent.type(tagInput(), "lll");
    await userEvent.click(await screen.findByRole("button", { name: longName }));

    await waitFor(() => {
      expect(mockAddTag).toHaveBeenCalledWith({
        path: { uid: "entity-1", name: longName },
      });
    });
  });

  it("tells the device tag limit apart from a missing permission", async () => {
    mockAddTag.mockRejectedValue({ status: 403, message: "tag limit reached" });
    renderPopover({ tags: [] });

    await openPopover();
    await userEvent.type(tagInput(), "newtag{Enter}");

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "This holds as many tags as it can. Remove one first.",
    );
  });

  it.each([
    ["a space", "bad tag"],
    ["too many characters", "a".repeat(65)],
  ])("does not call addTag for a tag with %s", async (_label, value) => {
    renderPopover({ tags: [] });

    await openPopover();
    await userEvent.type(tagInput(), `${value}{Enter}`);

    expect(mockAddTag).not.toHaveBeenCalled();
  });

  it("stops listing tags and hints at the rule once the name cannot become a tag", async () => {
    setTags(["web-old"]);
    renderPopover({ tags: [] });

    await openPopover();
    await userEvent.type(tagInput(), "web");
    await screen.findByRole("button", { name: /^web-old$/ });
    await userEvent.type(tagInput(), "/");

    expect(
      screen.getByText("Only letters, numbers, dots, dashes and underscores"),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /^web-old$/ }),
    ).not.toBeInTheDocument();
  });

  it("calls removeTag when remove button is clicked", async () => {
    mockRemoveTag.mockResolvedValue(undefined);
    renderPopover({ tags: ["alpha"] });

    await removeAlpha();

    await waitFor(() => {
      expect(mockRemoveTag).toHaveBeenCalledWith({
        path: { uid: "entity-1", name: "alpha" },
      });
    });
  });

  it("offers no remove button for a label the device reports", async () => {
    renderPopover({ tags: ["alpha", "device.shellhub.io/serial"] });

    const dialog = await openPopover();

    expect(
      within(dialog).getByRole("button", { name: /remove tag alpha/i }),
    ).toBeInTheDocument();
    expect(
      within(dialog).queryByRole("button", {
        name: /remove tag device\.shellhub\.io\/serial/i,
      }),
    ).not.toBeInTheDocument();
  });

  describe("error states", () => {
    it.each([
      ["a network error", new Error("network error"), null],
      ["a 403", { status: 403 }, /you don't have permission to add tags/i],
    ] as const)(
      "addTag rejecting with %s raises an alert",
      async (_label, rejection, message) => {
        mockAddTag.mockRejectedValue(rejection);
        setTags(["production"]);
        renderPopover({ tags: [] });

        await addProductionViaSuggestion();

        await waitFor(() => {
          const alert = screen.getByRole("alert");
          if (message) expect(alert).toHaveTextContent(message);
        });
      },
    );

    it.each([
      ["a 403", { status: 403 }, /you don't have permission to remove tags/i],
      [
        "a non-403 status",
        new Error("server error"),
        /failed to remove "alpha"/i,
      ],
    ] as const)(
      "removeTag rejecting with %s reports '%s'",
      async (_label, rejection, message) => {
        mockRemoveTag.mockRejectedValue(rejection);
        renderPopover({ tags: ["alpha"] });

        await removeAlpha();

        await waitFor(() => {
          expect(screen.getByRole("alert")).toHaveTextContent(message);
        });
      },
    );
  });
});

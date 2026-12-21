import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { useAuthStore } from "@/stores/authStore";
import { setTags } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import TagsPopover from "../TagsPopover";

const mockAddTag = vi.fn();
const mockRemoveTag = vi.fn();

function renderPopover(
  overrides: {
    uid?: string;
    tags?: string[];
    onFilterTag?: () => void;
    editLabel?: string;
  } = {},
) {
  return render(
    <TagsPopover
      uid={overrides.uid ?? "entity-1"}
      tags={overrides.tags ?? []}
      addTag={mockAddTag}
      removeTag={mockRemoveTag}
      onFilterTag={overrides.onFilterTag ?? vi.fn()}
      {...(overrides.editLabel ? { editLabel: overrides.editLabel } : {})}
    />,
    { wrapper: createTestWrapper() },
  );
}

async function openPopover(user: UserEvent) {
  await user.click(screen.getByRole("button", { name: /manage tags/i }));
  return screen.getByRole("dialog", { name: /manage tags/i });
}

function tagInput() {
  return screen.getByRole("textbox", { name: /search or create tag/i });
}

async function addProductionViaSuggestion(user: UserEvent) {
  await openPopover(user);
  await user.type(tagInput(), "prod");
  await user.click(
    await screen.findByRole("button", { name: /^production$/i }),
  );
}

async function removeAlpha(user: UserEvent) {
  const dialog = await openPopover(user);
  await user.click(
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
      const user = userEvent.setup();
      const onFilterTag = vi.fn();
      renderPopover({ tags: ["alpha"], onFilterTag });

      await user.click(screen.getByRole("button", { name: /^alpha$/i }));

      expect(onFilterTag).toHaveBeenCalledWith("alpha");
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
    const user = userEvent.setup();
    renderPopover();

    await openPopover(user);
    await user.keyboard("{Escape}");

    await waitFor(() => {
      expect(
        screen.queryByRole("dialog", { name: /manage tags/i }),
      ).not.toBeInTheDocument();
    });
  });

  it("replaces the tag input with a 'Max 3 tags' message at the limit", async () => {
    const user = userEvent.setup();
    renderPopover({ tags: ["alpha", "beta", "gamma"] });

    await openPopover(user);

    expect(screen.getByText(/max 3 tags/i)).toBeInTheDocument();
    expect(
      screen.queryByRole("textbox", { name: /search or create tag/i }),
    ).not.toBeInTheDocument();
  });

  it("calls addTag when a suggestion is clicked", async () => {
    const user = userEvent.setup();
    mockAddTag.mockResolvedValue(undefined);
    setTags(["production"]);
    renderPopover({ tags: [] });

    await addProductionViaSuggestion(user);

    await waitFor(() => {
      expect(mockAddTag).toHaveBeenCalledWith({
        path: { uid: "entity-1", name: "production" },
      });
    });
  });

  it.each([
    ["invalid characters", "bad-tag"],
    ["too few characters", "ab"],
  ])("does not call addTag for a tag with %s", async (_label, value) => {
    const user = userEvent.setup();
    renderPopover({ tags: [] });

    await openPopover(user);
    await user.type(tagInput(), `${value}{Enter}`);

    expect(mockAddTag).not.toHaveBeenCalled();
  });

  it("keeps listing matching tags while the name is too short to add", async () => {
    const user = userEvent.setup();
    setTags(["abacus"]);
    renderPopover({ tags: [] });

    await openPopover(user);
    await user.type(tagInput(), "ab");

    expect(screen.getByText("At least 3 characters")).toBeInTheDocument();
    expect(
      await screen.findByRole("button", { name: /^abacus$/ }),
    ).toBeInTheDocument();
  });

  it.each([
    {
      name: "a-",
      prefix: "a",
      rest: "-",
      tag: "data-old",
      hint: "At least 3 characters",
    },
    {
      name: "web-01",
      prefix: "web",
      rest: "-01",
      tag: "web-01-old",
      hint: "Only letters and numbers",
    },
  ])(
    'stops listing tags and hints "$hint" once "$name" cannot become a tag',
    async ({ prefix, rest, tag, hint }) => {
      const user = userEvent.setup();
      setTags([tag]);
      renderPopover({ tags: [] });

      await openPopover(user);
      await user.type(tagInput(), prefix);
      await screen.findByRole("button", { name: new RegExp(`^${tag}$`) });
      await user.type(tagInput(), rest);

      expect(screen.getByText(hint)).toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: new RegExp(`^${tag}$`) }),
      ).not.toBeInTheDocument();
    },
  );

  it("calls removeTag when remove button is clicked", async () => {
    const user = userEvent.setup();
    mockRemoveTag.mockResolvedValue(undefined);
    renderPopover({ tags: ["alpha"] });

    await removeAlpha(user);

    await waitFor(() => {
      expect(mockRemoveTag).toHaveBeenCalledWith({
        path: { uid: "entity-1", name: "alpha" },
      });
    });
  });

  describe("error states", () => {
    it.each([
      ["a network error", new Error("network error"), null],
      ["a 403", { status: 403 }, /you don't have permission to add tags/i],
    ] as const)(
      "addTag rejecting with %s raises an alert",
      async (_label, rejection, message) => {
        const user = userEvent.setup();
        mockAddTag.mockRejectedValue(rejection);
        setTags(["production"]);
        renderPopover({ tags: [] });

        await addProductionViaSuggestion(user);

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
        const user = userEvent.setup();
        mockRemoveTag.mockRejectedValue(rejection);
        renderPopover({ tags: ["alpha"] });

        await removeAlpha(user);

        await waitFor(() => {
          expect(screen.getByRole("alert")).toHaveTextContent(message);
        });
      },
    );
  });
});

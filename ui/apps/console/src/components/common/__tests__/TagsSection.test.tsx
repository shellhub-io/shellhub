import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http } from "msw";
import { jsonWithTotal, server, setTags } from "@/tests/msw";
import { mockTag } from "@/tests/factories";
import { createTestWrapper } from "@/tests/wrapper";
import { useAuthStore } from "@/stores/authStore";
import TagsSection from "../TagsSection";

type SetValue = (opts: {
  path: { uid: string; name: string };
  value: string | null;
}) => Promise<unknown>;

function renderTagsSection({
  uid = "test-uid",
  tags = [] as string[],
  values = {},
  addTag = vi.fn().mockResolvedValue(undefined),
  removeTag = vi.fn().mockResolvedValue(undefined),
  setValue,
}: Partial<{
  uid: string;
  tags: string[];
  values: Record<string, string>;
  addTag: (opts: { path: { uid: string; name: string } }) => Promise<unknown>;
  removeTag: (opts: {
    path: { uid: string; name: string };
  }) => Promise<unknown>;
  setValue: SetValue;
}> = {}) {
  const finalProps = { uid, tags, values, addTag, removeTag, setValue };
  return {
    addTag,
    removeTag,
    ...render(<TagsSection {...finalProps} />, {
      wrapper: createTestWrapper(),
    }),
  };
}

async function typeAndSubmit(input: string) {
  const user = userEvent.setup();
  await user.type(screen.getByLabelText("New tag"), input);
  await user.keyboard("{Enter}");
  return user;
}

describe("TagsSection", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useAuthStore.setState({ role: "owner" });
    setTags(["existing", "shared", "deploy"]);
  });

  describe("rendering", () => {
    it("displays tag pills for each provided tag", () => {
      renderTagsSection({ tags: ["web", "prod"] });
      expect(screen.getByText("web")).toBeInTheDocument();
      expect(screen.getByText("prod")).toBeInTheDocument();
    });

    it("shows a tag with a value as a chip holding its name and value", () => {
      renderTagsSection({
        tags: ["web", "serial"],
        values: { serial: "ABC123" },
        setValue: vi.fn<SetValue>(),
      });

      expect(screen.getByText("serial:")).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: "Edit the value of serial" }),
      ).toHaveTextContent("ABC123");
      expect(
        screen.queryByRole("button", { name: /clear the value/i }),
      ).not.toBeInTheDocument();
    });

    it("shows a label the device reports as read-only", () => {
      renderTagsSection({
        tags: ["web", "device.shellhub.io/serial"],
        values: { "device.shellhub.io/serial": "ABC123" },
        setValue: vi.fn<SetValue>(),
      });

      expect(screen.getByText("ABC123")).toBeInTheDocument();
      expect(
        screen.queryByRole("button", {
          name: "Edit the value of device.shellhub.io/serial",
        }),
      ).not.toBeInTheDocument();
      expect(
        screen.queryByRole("button", {
          name: "Remove tag device.shellhub.io/serial",
        }),
      ).not.toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: "Remove tag web" }),
      ).toBeInTheDocument();
    });

    it("shows a value as text when the entity cannot hold values", () => {
      renderTagsSection({ tags: ["serial"], values: { serial: "ABC123" } });

      expect(screen.getByText("ABC123")).toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: "Edit the value of serial" }),
      ).not.toBeInTheDocument();
    });

    it("offers the input past three tags", () => {
      renderTagsSection({ tags: ["aaa", "bbb", "ccc", "ddd"] });

      expect(screen.getByLabelText("New tag")).toBeInTheDocument();
    });

    it("leaves the value input out when the entity cannot hold values", () => {
      renderTagsSection();

      expect(screen.queryByLabelText("Tag value")).not.toBeInTheDocument();
    });
  });

  describe("permission gating", () => {
    it("hides editing controls when user lacks tag:edit permission", () => {
      useAuthStore.setState({ role: "observer" });
      renderTagsSection({ tags: ["web"] });
      expect(
        screen.queryByRole("button", { name: /remove tag/i }),
      ).not.toBeInTheDocument();
      expect(screen.queryByLabelText("New tag")).not.toBeInTheDocument();
    });
  });

  describe("adding a tag", () => {
    it("submits the tag on Enter and clears the input", async () => {
      const { addTag } = renderTagsSection();

      await typeAndSubmit("newtag");

      await waitFor(() => {
        expect(addTag).toHaveBeenCalledWith({
          path: { uid: "test-uid", name: "newtag" },
        });
      });
      expect(screen.getByLabelText("New tag")).toHaveValue("");
    });

    it("submits the tag when clicking the add button", async () => {
      const user = userEvent.setup();
      const { addTag } = renderTagsSection();

      await user.type(screen.getByLabelText("New tag"), "newtag");
      await user.click(screen.getByRole("button", { name: "Add tag" }));

      await waitFor(() => {
        expect(addTag).toHaveBeenCalledWith({
          path: { uid: "test-uid", name: "newtag" },
        });
      });
    });

    it.each([
      { input: "a".repeat(65), message: "At most 64 characters" },
      {
        input: "my/tag",
        message: "Only letters, numbers, dots, dashes and underscores",
      },
    ])('rejects "$input" with validation error', async ({ input, message }) => {
      const { addTag } = renderTagsSection();

      await typeAndSubmit(input);

      expect(screen.getByRole("alert")).toHaveTextContent(message);
      expect(addTag).not.toHaveBeenCalled();
    });

    it("rejects a tag that is already assigned", async () => {
      const { addTag } = renderTagsSection({ tags: ["existing"] });

      await typeAndSubmit("existing");

      expect(screen.getByRole("alert")).toHaveTextContent(
        "This tag is already added.",
      );
      expect(addTag).not.toHaveBeenCalled();
    });

    it.each([
      {
        server: "tag limit reached",
        message: "This holds as many tags as it can. Remove one first.",
      },
      {
        server: "namespace tag limit reached",
        message:
          "The namespace holds as many tags as it can. Delete one first.",
      },
    ])(
      "tells a limit apart from a missing permission: $server",
      async ({ server, message }) => {
        renderTagsSection({
          addTag: vi.fn().mockRejectedValue({ status: 403, message: server }),
        });

        await typeAndSubmit("newtag");

        await waitFor(() => {
          expect(screen.getByRole("alert")).toHaveTextContent(message);
        });
      },
    );

    it.each([
      { status: 403, message: "You don't have permission to add tags." },
      { status: 400, message: /not a valid tag name/ },
    ])("shows API error for status $status", async ({ status, message }) => {
      renderTagsSection({
        addTag: vi.fn().mockRejectedValue({ status }),
      });

      await typeAndSubmit("newtag");

      await waitFor(() => {
        expect(screen.getByRole("alert")).toHaveTextContent(message);
      });
    });

    it("shows generic error on unknown failure", async () => {
      renderTagsSection({
        addTag: vi.fn().mockRejectedValue(new Error("network")),
      });

      await typeAndSubmit("newtag");

      await waitFor(() => {
        expect(screen.getByRole("alert")).toHaveTextContent(
          "Failed to add tag.",
        );
      });
    });
  });

  describe("setting a value", () => {
    it("sets the value typed next to a new tag", async () => {
      const user = userEvent.setup();
      const setValue = vi.fn<SetValue>().mockResolvedValue(undefined);
      const { addTag } = renderTagsSection({ setValue });

      await user.type(screen.getByLabelText("Tag value"), "ABC123");
      await typeAndSubmit("serial");

      await waitFor(() => {
        expect(setValue).toHaveBeenCalledWith({
          path: { uid: "test-uid", name: "serial" },
          value: "ABC123",
        });
      });
      expect(addTag).not.toHaveBeenCalled();
      expect(screen.getByLabelText("Tag value")).toHaveValue("");
    });

    it("moves to the value after a suggestion is picked, then adds the tag with it", async () => {
      const user = userEvent.setup();
      const setValue = vi.fn<SetValue>().mockResolvedValue(undefined);
      const { addTag } = renderTagsSection({ setValue });

      await user.type(screen.getByLabelText("New tag"), "dep");
      await user.click(screen.getByRole("option", { name: "deploy" }));

      expect(screen.getByLabelText("New tag")).toHaveValue("deploy");
      expect(screen.getByLabelText("Tag value")).toHaveFocus();
      expect(addTag).not.toHaveBeenCalled();
      expect(setValue).not.toHaveBeenCalled();

      await user.keyboard("prod{Enter}");

      await waitFor(() => {
        expect(setValue).toHaveBeenCalledWith({
          path: { uid: "test-uid", name: "deploy" },
          value: "prod",
        });
      });
    });

    it("adds a picked tag without a value when the value is left empty", async () => {
      const user = userEvent.setup();
      const setValue = vi.fn<SetValue>().mockResolvedValue(undefined);
      const { addTag } = renderTagsSection({ setValue });

      await user.type(screen.getByLabelText("New tag"), "brandnew");
      await user.click(screen.getByRole("option", { name: /brandnew/ }));
      expect(screen.getByLabelText("Tag value")).toHaveFocus();
      await user.keyboard("{Enter}");

      await waitFor(() => {
        expect(addTag).toHaveBeenCalledWith({
          path: { uid: "test-uid", name: "brandnew" },
        });
      });
      expect(setValue).not.toHaveBeenCalled();
    });

    it("replaces the value of a tag the device already carries", async () => {
      const user = userEvent.setup();
      const setValue = vi.fn<SetValue>().mockResolvedValue(undefined);
      renderTagsSection({
        tags: ["serial"],
        values: { serial: "ABC123" },
        setValue,
      });

      await user.type(screen.getByLabelText("Tag value"), "XYZ999");
      await typeAndSubmit("serial");

      await waitFor(() => {
        expect(setValue).toHaveBeenCalledWith({
          path: { uid: "test-uid", name: "serial" },
          value: "XYZ999",
        });
      });
    });

    it("edits a value in place", async () => {
      const user = userEvent.setup();
      const setValue = vi.fn<SetValue>().mockResolvedValue(undefined);
      renderTagsSection({
        tags: ["serial"],
        values: { serial: "ABC123" },
        setValue,
      });

      await user.click(
        screen.getByRole("button", { name: "Edit the value of serial" }),
      );
      const field = screen.getByRole("textbox", { name: "Value of serial" });
      expect(field).toHaveValue("ABC123");
      await user.clear(field);
      await user.type(field, "XYZ999{Enter}");

      await waitFor(() => {
        expect(setValue).toHaveBeenCalledWith({
          path: { uid: "test-uid", name: "serial" },
          value: "XYZ999",
        });
      });
    });

    it("leaves the value unchanged when the edit is cancelled", async () => {
      const user = userEvent.setup();
      const setValue = vi.fn<SetValue>().mockResolvedValue(undefined);
      renderTagsSection({
        tags: ["serial"],
        values: { serial: "ABC123" },
        setValue,
      });

      await user.click(
        screen.getByRole("button", { name: "Edit the value of serial" }),
      );
      await user.type(
        screen.getByRole("textbox", { name: "Value of serial" }),
        "more{Escape}",
      );

      expect(setValue).not.toHaveBeenCalled();
      expect(
        screen.getByRole("button", { name: "Edit the value of serial" }),
      ).toHaveTextContent("ABC123");
    });

    it("turns a tag with a value back into a plain tag when the value is emptied", async () => {
      const user = userEvent.setup();
      const setValue = vi.fn<SetValue>().mockResolvedValue(undefined);
      renderTagsSection({
        tags: ["serial"],
        values: { serial: "ABC123" },
        setValue,
      });

      await user.click(
        screen.getByRole("button", { name: "Edit the value of serial" }),
      );
      const field = screen.getByRole("textbox", { name: "Value of serial" });
      await user.clear(field);
      await user.type(field, "{Enter}");

      await waitFor(() => {
        expect(setValue).toHaveBeenCalledWith({
          path: { uid: "test-uid", name: "serial" },
          value: null,
        });
      });
    });

    it("removes a tag that holds a value", async () => {
      const user = userEvent.setup();
      const { removeTag } = renderTagsSection({
        tags: ["serial"],
        values: { serial: "ABC123" },
        setValue: vi.fn<SetValue>(),
      });

      await user.click(
        screen.getByRole("button", { name: "Remove tag serial" }),
      );

      await waitFor(() => {
        expect(removeTag).toHaveBeenCalledWith({
          path: { uid: "test-uid", name: "serial" },
        });
      });
    });
  });

  describe("removing a tag", () => {
    it("calls removeTag with the correct tag name", async () => {
      const user = userEvent.setup();
      const { removeTag } = renderTagsSection({ tags: ["prod"] });

      await user.click(
        screen.getByRole("button", { name: /remove tag prod/i }),
      );

      await waitFor(() => {
        expect(removeTag).toHaveBeenCalledWith({
          path: { uid: "test-uid", name: "prod" },
        });
      });
    });

    it("shows permission error on 403", async () => {
      const user = userEvent.setup();
      renderTagsSection({
        tags: ["prod"],
        removeTag: vi.fn().mockRejectedValue({ status: 403 }),
      });

      await user.click(
        screen.getByRole("button", { name: /remove tag prod/i }),
      );

      await waitFor(() => {
        expect(screen.getByRole("alert")).toHaveTextContent(
          "You don't have permission to remove tags.",
        );
      });
    });

    it("shows generic error on unknown failure", async () => {
      const user = userEvent.setup();
      renderTagsSection({
        tags: ["prod"],
        removeTag: vi.fn().mockRejectedValue(new Error("network")),
      });

      await user.click(
        screen.getByRole("button", { name: /remove tag prod/i }),
      );

      await waitFor(() => {
        expect(screen.getByRole("alert")).toHaveTextContent(
          'Failed to remove "prod".',
        );
      });
    });
  });

  describe("search/autocomplete", () => {
    it("shows suggestions matching typed input and hides non-matching ones", async () => {
      const user = userEvent.setup();
      renderTagsSection();

      await user.type(screen.getByLabelText("New tag"), "shar");

      expect(screen.getByText("shared")).toBeInTheDocument();
      expect(screen.queryByText("deploy")).not.toBeInTheDocument();
    });

    it("shows the Create option for a tag that does not exist yet", async () => {
      const user = userEvent.setup();
      renderTagsSection();

      await user.type(screen.getByLabelText("New tag"), "brandnew");

      expect(screen.getByText(/Create/)).toBeInTheDocument();
    });

    it("adds the tag when clicking a suggestion", async () => {
      const user = userEvent.setup();
      const { addTag } = renderTagsSection();

      await user.type(screen.getByLabelText("New tag"), "dep");
      await user.click(screen.getByRole("option", { name: "deploy" }));

      await waitFor(() => {
        expect(addTag).toHaveBeenCalledWith({
          path: { uid: "test-uid", name: "deploy" },
        });
      });
    });

    it("adds an existing tag named longer than a new tag may be", async () => {
      const longName = "l".repeat(70);
      setTags([longName]);
      const user = userEvent.setup();
      const { addTag } = renderTagsSection();

      await user.type(screen.getByLabelText("New tag"), "lll");
      await user.click(screen.getByRole("option", { name: longName }));

      await waitFor(() => {
        expect(addTag).toHaveBeenCalledWith({
          path: { uid: "test-uid", name: longName },
        });
      });
    });

    it("adds a tag over 64 characters when the namespace has more tags than the first page", async () => {
      server.use(
        http.get("*/api/tags", () =>
          jsonWithTotal([mockTag({ name: "other" })], 150),
        ),
      );
      const longName = "l".repeat(70);
      const user = userEvent.setup();
      const { addTag } = renderTagsSection();
      const input = screen.getByLabelText("New tag");

      await user.type(input, "oth");
      await screen.findByRole("option", { name: "other" });
      await user.clear(input);
      await user.type(input, longName);
      await user.click(screen.getByRole("button", { name: "Add tag" }));

      await waitFor(() => {
        expect(addTag).toHaveBeenCalledWith({
          path: { uid: "test-uid", name: longName },
        });
      });
    });

    it("selects a suggestion with ArrowDown + Enter", async () => {
      const user = userEvent.setup();
      const { addTag } = renderTagsSection();
      const input = screen.getByLabelText("New tag");

      await user.type(input, "dep");
      await user.keyboard("{ArrowDown}{Enter}");

      await waitFor(() => {
        expect(addTag).toHaveBeenCalledWith({
          path: { uid: "test-uid", name: "deploy" },
        });
      });
    });

    it("wraps around when arrowing past the last option", async () => {
      const user = userEvent.setup();
      renderTagsSection();
      const input = screen.getByLabelText("New tag");

      await user.type(input, "e");

      const optionCount = screen.getAllByRole("option").length;
      for (let i = 0; i < optionCount; i++) {
        await user.keyboard("{ArrowDown}");
      }
      await user.keyboard("{ArrowDown}");

      const firstOption = screen.getAllByRole("option")[0];
      expect(firstOption).toHaveAttribute("aria-selected", "true");
    });
  });
});

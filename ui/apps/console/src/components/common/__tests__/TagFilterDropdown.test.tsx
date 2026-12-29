import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { setTags } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import TagFilterDropdown from "../TagFilterDropdown";

function renderDropdown(
  overrides: Partial<{
    filterTags: string[];
    onAdd: (tag: string) => void;
    onRemove: (tag: string) => void;
    onClearAll: () => void;
    onManageTags: () => void;
  }> = {},
) {
  const defaults = {
    filterTags: [] as string[],
    onAdd: vi.fn(),
    onRemove: vi.fn(),
    onClearAll: vi.fn(),
    onManageTags: vi.fn(),
  };
  const props = { ...defaults, ...overrides };
  return {
    onAdd: props.onAdd,
    onRemove: props.onRemove,
    onClearAll: props.onClearAll,
    onManageTags: props.onManageTags,
    ...render(<TagFilterDropdown {...props} />, {
      wrapper: createTestWrapper(),
    }),
  };
}

describe("TagFilterDropdown", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    setTags(["alpha", "beta", "gamma"]);
  });

  describe("trigger button", () => {
    it("does not show a count badge when no tags are active", () => {
      renderDropdown({ filterTags: [] });
      const btn = screen.getByRole("button", { name: /tags/i });
      expect(btn.textContent?.match(/\d/)).toBeNull();
    });

    it("shows a count badge with the number of active filter tags", () => {
      renderDropdown({ filterTags: ["alpha", "beta"] });
      const btn = screen.getByRole("button", { name: /tags/i });
      expect(btn.textContent).toContain("2");
    });
  });

  describe("opening the popover", () => {
    it("clears the search state when reopened", async () => {
      const user = userEvent.setup();
      renderDropdown();
      const trigger = screen.getByRole("button", { name: /tags/i });

      await user.click(trigger);
      const input = await screen.findByRole("textbox", {
        name: /search tags/i,
      });
      await user.type(input, "alp");
      expect(input).toHaveValue("alp");

      await user.click(trigger);
      await user.click(trigger);

      expect(screen.getByRole("textbox", { name: /search tags/i })).toHaveValue(
        "",
      );
    });
  });

  describe("search filtering", () => {
    it("filters the tag list as the user types in the search input", async () => {
      const user = userEvent.setup();
      renderDropdown();
      await user.click(screen.getByRole("button", { name: /tags/i }));
      await screen.findByRole("menuitemcheckbox", { name: /^alpha$/i });

      await user.type(
        screen.getByRole("textbox", { name: /search tags/i }),
        "alp",
      );

      expect(
        screen.getByRole("menuitemcheckbox", { name: /^alpha$/i }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("menuitemcheckbox", { name: /^beta$/i }),
      ).not.toBeInTheDocument();
      expect(
        screen.queryByRole("menuitemcheckbox", { name: /^gamma$/i }),
      ).not.toBeInTheDocument();
    });

    it("shows 'No tags found' when search matches nothing", async () => {
      const user = userEvent.setup();
      renderDropdown();
      await user.click(screen.getByRole("button", { name: /tags/i }));
      await screen.findByRole("menuitemcheckbox", { name: /^alpha$/i });

      await user.type(
        screen.getByRole("textbox", { name: /search tags/i }),
        "zzznomatch",
      );

      expect(screen.getByText("No tags found")).toBeInTheDocument();
    });

    it("is case-insensitive when filtering", async () => {
      const user = userEvent.setup();
      renderDropdown();
      await user.click(screen.getByRole("button", { name: /tags/i }));
      await screen.findByRole("menuitemcheckbox", { name: /^alpha$/i });

      await user.type(
        screen.getByRole("textbox", { name: /search tags/i }),
        "ALP",
      );

      expect(
        screen.getByRole("menuitemcheckbox", { name: /^alpha$/i }),
      ).toBeInTheDocument();
    });
  });

  describe("keyboard", () => {
    async function openFromKeyboard(user: ReturnType<typeof userEvent.setup>) {
      await user.tab();
      await user.keyboard("{Enter}");
      const search = await screen.findByRole("textbox", {
        name: /search tags/i,
      });
      await waitFor(() => expect(search).toHaveFocus());
      await screen.findByRole("menuitemcheckbox", { name: /^alpha$/i });
      return search;
    }

    it("filters by what is typed right after opening", async () => {
      const user = userEvent.setup();
      renderDropdown();

      const search = await openFromKeyboard(user);
      await user.keyboard("bet");

      expect(search).toHaveValue("bet");
      expect(
        screen.queryByRole("menuitemcheckbox", { name: /^alpha$/i }),
      ).not.toBeInTheDocument();
    });

    it("moves from the search field across the tags with the arrow keys", async () => {
      const user = userEvent.setup();
      renderDropdown();
      await openFromKeyboard(user);

      await user.keyboard("{ArrowDown}");
      expect(
        screen.getByRole("menuitemcheckbox", { name: /^alpha$/i }),
      ).toHaveFocus();

      await user.keyboard("{ArrowDown}");
      expect(
        screen.getByRole("menuitemcheckbox", { name: /^beta$/i }),
      ).toHaveFocus();
    });

    it("moves across the tags with Tab", async () => {
      const user = userEvent.setup();
      renderDropdown();
      await openFromKeyboard(user);

      await user.tab();
      await user.tab();

      expect(
        screen.getByRole("menuitemcheckbox", { name: /^beta$/i }),
      ).toHaveFocus();
    });

    it("starts from the first match again after going back to the search field", async () => {
      const user = userEvent.setup();
      renderDropdown();
      const search = await openFromKeyboard(user);

      await user.keyboard("{ArrowDown}{ArrowDown}");
      await user.click(search);
      await user.keyboard("a{ArrowDown}");

      expect(search).toHaveValue("a");
      expect(
        screen.getByRole("menuitemcheckbox", { name: /^alpha$/i }),
      ).toHaveFocus();
    });

    it("toggles the focused tag with Enter and stays open", async () => {
      const user = userEvent.setup();
      const { onAdd } = renderDropdown();
      await openFromKeyboard(user);

      await user.keyboard("{ArrowDown}{Enter}");

      expect(onAdd).toHaveBeenCalledWith("alpha");
      expect(screen.getByRole("menu")).toBeInTheDocument();
    });

    it("keeps typing in the search field while the mouse is over a tag", async () => {
      const user = userEvent.setup();
      const { onAdd } = renderDropdown();
      const search = await openFromKeyboard(user);

      await user.keyboard("al");
      await user.hover(
        screen.getByRole("menuitemcheckbox", { name: /^alpha$/i }),
      );
      await user.keyboard("p ");

      expect(search).toHaveFocus();
      expect(search).toHaveValue("alp ");
      expect(onAdd).not.toHaveBeenCalled();
    });

    it("closes on Escape from the search field", async () => {
      const user = userEvent.setup();
      renderDropdown();
      await openFromKeyboard(user);

      await user.keyboard("{Escape}");

      expect(screen.queryByRole("menu")).not.toBeInTheDocument();
    });
  });

  it("exposes which tags are active", async () => {
    const user = userEvent.setup();
    renderDropdown({ filterTags: ["alpha"] });

    await user.click(screen.getByRole("button", { name: /tags/i }));

    expect(
      await screen.findByRole("menuitemcheckbox", { name: /^alpha$/i }),
    ).toBeChecked();
    expect(
      screen.getByRole("menuitemcheckbox", { name: /^beta$/i }),
    ).not.toBeChecked();
  });

  describe("adding a tag", () => {
    it("calls onAdd when an inactive tag is clicked", async () => {
      const user = userEvent.setup();
      const onAdd = vi.fn();
      renderDropdown({ filterTags: [], onAdd });

      await user.click(screen.getByRole("button", { name: /tags/i }));
      await user.click(
        await screen.findByRole("menuitemcheckbox", { name: /^alpha$/i }),
      );

      expect(onAdd).toHaveBeenCalledWith("alpha");
    });
  });

  describe("removing a tag (toggle)", () => {
    it("calls onRemove when an active tag is clicked", async () => {
      const user = userEvent.setup();
      const onRemove = vi.fn();
      renderDropdown({ filterTags: ["alpha"], onRemove });

      await user.click(screen.getByRole("button", { name: /tags/i }));
      await user.click(
        await screen.findByRole("menuitemcheckbox", { name: /^alpha$/i }),
      );

      expect(onRemove).toHaveBeenCalledWith("alpha");
    });
  });

  describe("clear all button", () => {
    it("calls onClearAll when Clear all is clicked", async () => {
      const user = userEvent.setup();
      const onClearAll = vi.fn();
      renderDropdown({ filterTags: ["alpha"], onClearAll });

      await user.click(screen.getByRole("button", { name: /tags/i }));
      await screen.findByRole("textbox", { name: /search tags/i });
      await user.click(screen.getByRole("menuitem", { name: /clear all/i }));

      expect(onClearAll).toHaveBeenCalledTimes(1);
      expect(screen.queryByRole("menu")).not.toBeInTheDocument();
    });
  });

  describe("manage tags button", () => {
    it("calls onManageTags when the button is clicked", async () => {
      const user = userEvent.setup();
      const onManageTags = vi.fn();
      renderDropdown({ onManageTags });

      await user.click(screen.getByRole("button", { name: /tags/i }));
      await screen.findByRole("textbox", { name: /search tags/i });
      await user.click(screen.getByRole("menuitem", { name: /manage tags/i }));

      expect(onManageTags).toHaveBeenCalledTimes(1);
      expect(screen.queryByRole("menu")).not.toBeInTheDocument();
    });
  });
});

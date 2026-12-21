import { render, screen } from "@testing-library/react";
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
    filterTags: [],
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
      const input = await screen.findByPlaceholderText("Search tags...");
      await user.type(input, "alp");
      expect(input).toHaveValue("alp");

      await user.click(trigger);
      await user.click(trigger);

      expect(screen.getByPlaceholderText("Search tags...")).toHaveValue("");
    });
  });

  describe("search filtering", () => {
    it("filters the tag list as the user types in the search input", async () => {
      const user = userEvent.setup();
      renderDropdown();
      await user.click(screen.getByRole("button", { name: /tags/i }));
      await screen.findByRole("button", { name: /^alpha$/i });

      await user.type(screen.getByPlaceholderText("Search tags..."), "alp");

      expect(
        screen.getByRole("button", { name: /^alpha$/i }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: /^beta$/i }),
      ).not.toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: /^gamma$/i }),
      ).not.toBeInTheDocument();
    });

    it("shows 'No tags found' when search matches nothing", async () => {
      const user = userEvent.setup();
      renderDropdown();
      await user.click(screen.getByRole("button", { name: /tags/i }));
      await screen.findByRole("button", { name: /^alpha$/i });

      await user.type(
        screen.getByPlaceholderText("Search tags..."),
        "zzznomatch",
      );

      expect(screen.getByText("No tags found")).toBeInTheDocument();
    });

    it("is case-insensitive when filtering", async () => {
      const user = userEvent.setup();
      renderDropdown();
      await user.click(screen.getByRole("button", { name: /tags/i }));
      await screen.findByRole("button", { name: /^alpha$/i });

      await user.type(screen.getByPlaceholderText("Search tags..."), "ALP");

      expect(
        screen.getByRole("button", { name: /^alpha$/i }),
      ).toBeInTheDocument();
    });
  });

  describe("adding a tag", () => {
    it("calls onAdd when an inactive tag is clicked", async () => {
      const user = userEvent.setup();
      const onAdd = vi.fn();
      renderDropdown({ filterTags: [], onAdd });

      await user.click(screen.getByRole("button", { name: /tags/i }));
      await user.click(await screen.findByRole("button", { name: /^alpha$/i }));

      expect(onAdd).toHaveBeenCalledWith("alpha");
    });
  });

  describe("removing a tag (toggle)", () => {
    it("calls onRemove when an active tag is clicked", async () => {
      const user = userEvent.setup();
      const onRemove = vi.fn();
      renderDropdown({ filterTags: ["alpha"], onRemove });

      await user.click(screen.getByRole("button", { name: /tags/i }));
      await user.click(await screen.findByRole("button", { name: /^alpha$/i }));

      expect(onRemove).toHaveBeenCalledWith("alpha");
    });
  });

  describe("clear all button", () => {
    it("calls onClearAll when Clear all is clicked", async () => {
      const user = userEvent.setup();
      const onClearAll = vi.fn();
      renderDropdown({ filterTags: ["alpha"], onClearAll });

      await user.click(screen.getByRole("button", { name: /tags/i }));
      await screen.findByPlaceholderText("Search tags...");
      await user.click(screen.getByRole("button", { name: /clear all/i }));

      expect(onClearAll).toHaveBeenCalledTimes(1);
    });
  });

  describe("manage tags button", () => {
    it("calls onManageTags when the button is clicked", async () => {
      const user = userEvent.setup();
      const onManageTags = vi.fn();
      renderDropdown({ onManageTags });

      await user.click(screen.getByRole("button", { name: /tags/i }));
      await screen.findByPlaceholderText("Search tags...");
      await user.click(screen.getByRole("button", { name: /manage tags/i }));

      expect(onManageTags).toHaveBeenCalledTimes(1);
    });
  });
});

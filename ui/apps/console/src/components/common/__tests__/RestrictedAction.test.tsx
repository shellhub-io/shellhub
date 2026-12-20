import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, it, expect, beforeEach } from "vitest";
import { useAuthStore } from "@/stores/authStore";
import { isInert } from "@/tests/inert";
import RestrictedAction from "../RestrictedAction";

const RESTRICTED = "You don't have permission to perform this action.";

beforeEach(() => {
  useAuthStore.setState({ role: null });
});

describe("RestrictedAction", () => {
  describe("when the user has permission", () => {
    beforeEach(() => {
      useAuthStore.setState({ role: "administrator" });
    });

    it("renders the child undisabled and lets it be clicked", async () => {
      const user = userEvent.setup();
      let clicked = false;
      render(
        <RestrictedAction permission="PublicKeyCreate">
          <button
            type="button"
            onClick={() => {
              clicked = true;
            }}
          >
            Add Key
          </button>
        </RestrictedAction>,
      );
      const button = screen.getByRole("button", { name: "Add Key" });
      expect(screen.queryByTitle(RESTRICTED)).not.toBeInTheDocument();

      await user.click(button);
      expect(clicked).toBe(true);
    });
  });

  describe("when the user lacks permission", () => {
    beforeEach(() => {
      useAuthStore.setState({ role: "observer" });
    });

    it("marks the wrapper aria-disabled, inert, and titled with the default message", () => {
      render(
        <RestrictedAction permission="PublicKeyCreate">
          <button type="button">Add Key</button>
        </RestrictedAction>,
      );
      const button = screen.getByRole("button", { name: "Add Key" });
      const wrapper = screen.getByTitle(RESTRICTED);
      expect(wrapper).toHaveAttribute("aria-disabled", "true");
      expect(wrapper).toContainElement(button);
      expect(isInert(button)).toBe(true);
    });
  });

  describe("role transitions", () => {
    it("switches from restricted to allowed when role upgrades", () => {
      useAuthStore.setState({ role: "observer" });
      const { rerender } = render(
        <RestrictedAction permission="DeviceRemove">
          <button type="button">Delete</button>
        </RestrictedAction>,
      );
      expect(screen.getByTitle(RESTRICTED)).toHaveAttribute(
        "aria-disabled",
        "true",
      );

      useAuthStore.setState({ role: "administrator" });
      rerender(
        <RestrictedAction permission="DeviceRemove">
          <button type="button">Delete</button>
        </RestrictedAction>,
      );
      expect(screen.getByRole("button")).toBeInTheDocument();
      expect(screen.queryByTitle(RESTRICTED)).not.toBeInTheDocument();
    });
  });

  it("renders the child as it is when given no action to check", () => {
    render(
      <RestrictedAction>
        <button type="button">Download</button>
      </RestrictedAction>,
    );
    expect(
      screen.getByRole("button", { name: "Download" }),
    ).toBeInTheDocument();
    expect(screen.queryByTitle(RESTRICTED)).not.toBeInTheDocument();
  });
});

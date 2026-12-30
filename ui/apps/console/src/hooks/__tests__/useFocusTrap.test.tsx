import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
vi.unmock("@/hooks/useFocusTrap");
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useLayoutEffect, useRef, useState } from "react";
import { useFocusTrap } from "../useFocusTrap";
function Trap({
  active,
  buttons = ["First", "Second", "Third"],
}: {
  active: boolean;
  buttons?: string[];
}) {
  const ref = useRef<HTMLDivElement>(null);
  useFocusTrap(ref, active);

  return (
    <div>
      <button type="button">Outside</button>
      <div ref={ref}>
        {buttons.map((label) => (
          <button type="button" key={label}>
            {label}
          </button>
        ))}
      </div>
    </div>
  );
}

function DismissFirstTrap({ onlyDismiss = false }: { onlyDismiss?: boolean }) {
  const ref = useRef<HTMLDivElement>(null);
  useFocusTrap(ref, true);

  return (
    <div ref={ref}>
      <button type="button" data-dismiss>
        Close
      </button>
      {!onlyDismiss && <button type="button">Name</button>}
    </div>
  );
}

function AutofocusTrap({
  browserFocuses = false,
}: {
  browserFocuses?: boolean;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useFocusTrap(ref, true);
  const copy = useRef<HTMLButtonElement>(null);
  useLayoutEffect(() => {
    if (browserFocuses) copy.current?.focus();
  }, [browserFocuses]);

  return (
    <div ref={ref}>
      <button ref={copy} type="button">
        Copy
      </button>
      <input aria-label="Login" data-autofocus />
    </div>
  );
}

function ToggleTrap() {
  const [active, setActive] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useFocusTrap(ref, active);

  return (
    <div>
      <button type="button" onClick={() => setActive((v) => !v)}>
        Toggle
      </button>
      <div ref={ref}>
        <button type="button">Inside</button>
      </div>
    </div>
  );
}

describe("useFocusTrap", () => {
  beforeEach(() => {
    vi.spyOn(window, "requestAnimationFrame").mockImplementation((cb) => {
      cb(0);
      return 0;
    });
    vi.spyOn(window, "cancelAnimationFrame").mockImplementation(() => {});
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  describe("when active=false", () => {
    it("does not move focus into the container", () => {
      render(<Trap active={false} />);
      expect(document.body).toHaveFocus();
    });
  });

  describe("when active=true", () => {
    it("moves focus to the first focusable element", () => {
      render(<Trap active={true} />);
      expect(screen.getByRole("button", { name: "First" })).toHaveFocus();
    });

    it("passes over a dismiss button to the next element", () => {
      render(<DismissFirstTrap />);
      expect(screen.getByRole("button", { name: "Name" })).toHaveFocus();
    });

    it("lands on the element marked data-autofocus", () => {
      render(<AutofocusTrap />);
      expect(screen.getByRole("textbox", { name: "Login" })).toHaveFocus();
    });

    it("moves to the marked element when the browser focused another first", () => {
      render(<AutofocusTrap browserFocuses />);
      expect(screen.getByRole("textbox", { name: "Login" })).toHaveFocus();
    });

    it("leaves focus on an element focused inside before the first frame", () => {
      let nextFrame: FrameRequestCallback = () => {};
      vi.mocked(window.requestAnimationFrame).mockImplementation((cb) => {
        nextFrame = cb;
        return 0;
      });
      render(<Trap active={true} />);
      const second = screen.getByRole("button", { name: "Second" });
      second.focus();
      nextFrame(0);
      expect(second).toHaveFocus();
    });

    it("falls back to a dismiss button when nothing else can take focus", () => {
      render(<DismissFirstTrap onlyDismiss />);
      expect(screen.getByRole("button", { name: "Close" })).toHaveFocus();
    });

    it("wraps Tab forward from the last element to the first", async () => {
      const user = userEvent.setup({ document });
      render(<Trap active={true} />);

      await user.tab();
      await user.tab();

      expect(screen.getByRole("button", { name: "Third" })).toHaveFocus();

      await user.tab();
      expect(screen.getByRole("button", { name: "First" })).toHaveFocus();
    });

    it("wraps Shift+Tab backward from the first element to the last", async () => {
      const user = userEvent.setup({ document });
      render(<Trap active={true} />);

      expect(screen.getByRole("button", { name: "First" })).toHaveFocus();
      await user.tab({ shift: true });
      expect(screen.getByRole("button", { name: "Third" })).toHaveFocus();
    });

    it("does not trap Tab when focus is on a middle element", async () => {
      const user = userEvent.setup({ document });
      render(<Trap active={true} />);

      await user.tab();
      expect(screen.getByRole("button", { name: "Second" })).toHaveFocus();
    });
  });

  describe("restoring focus on deactivation", () => {
    it("restores focus to the previously focused element when the trap is deactivated", async () => {
      const user = userEvent.setup({ document });
      render(<ToggleTrap />);

      const trigger = screen.getByRole("button", { name: "Toggle" });
      trigger.focus();
      expect(trigger).toHaveFocus();

      await user.click(trigger);
      expect(screen.getByRole("button", { name: "Inside" })).toHaveFocus();

      await user.click(trigger);
      expect(trigger).toHaveFocus();
    });
  });

  describe("cleanup on unmount", () => {
    it("removes the keydown listener when the component unmounts", () => {
      const removeListener = vi.spyOn(
        HTMLDivElement.prototype,
        "removeEventListener",
      );

      const { unmount } = render(<Trap active={true} />);
      unmount();

      expect(removeListener).toHaveBeenCalledWith(
        "keydown",
        expect.any(Function),
      );
      removeListener.mockRestore();
    });
  });

  describe("edge case — no focusable elements", () => {
    it("handles Tab gracefully when the container has no focusable children", async () => {
      function EmptyTrap() {
        const ref = useRef<HTMLDivElement>(null);
        useFocusTrap(ref, true);
        return (
          <div ref={ref}>
            <span>Not focusable</span>
          </div>
        );
      }

      const user = userEvent.setup({ document });
      render(<EmptyTrap />);
      await expect(user.tab()).resolves.toBeUndefined();
    });
  });
});

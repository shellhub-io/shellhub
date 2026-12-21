import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { acceptAll } from "@/test/consent";
import { ExitOffer } from "../ExitOffer";

function leaveThroughTop() {
  // eslint-disable-next-line testing-library/prefer-user-event -- userEvent cannot leave the document with a clientY
  fireEvent.mouseLeave(document.documentElement, { clientY: -1 });
}

afterEach(() => {
  window.localStorage.clear();
  delete window.dataLayer;
  vi.restoreAllMocks();
});

describe("ExitOffer", () => {
  it("reports the offer opening to a visitor who accepted cookies", () => {
    acceptAll();
    window.dataLayer = [];
    render(<ExitOffer />);

    leaveThroughTop();

    expect(window.dataLayer).toEqual([{ event: "exit_offer_shown" }]);
  });

  it("offers the recorded demo when the pointer leaves through the top", () => {
    render(<ExitOffer />);
    expect(screen.queryByRole("dialog")).toBeNull();

    leaveThroughTop();

    expect(
      screen.getByRole("dialog", { name: "Not ready for a call?" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Watch the demo" }),
    ).toHaveAttribute("href", "/demo/watch?from=demo-exit");
  });

  it("stays shut when the pointer leaves through a side or the bottom", () => {
    render(<ExitOffer />);

    // eslint-disable-next-line testing-library/prefer-user-event -- userEvent cannot leave the document with a clientY
    fireEvent.mouseLeave(document.documentElement, { clientY: 300 });

    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("offers it once per browser", async () => {
    const user = userEvent.setup();
    const { unmount } = render(<ExitOffer />);
    leaveThroughTop();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).toBeNull();
    unmount();

    render(<ExitOffer />);
    leaveThroughTop();

    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("offers it once even when the browser refuses storage", async () => {
    const user = userEvent.setup();
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new DOMException("blocked", "SecurityError");
    });
    render(<ExitOffer />);
    leaveThroughTop();
    expect(
      screen.getByRole("dialog", { name: "Not ready for a call?" }),
    ).toBeInTheDocument();
    await user.keyboard("{Escape}");

    leaveThroughTop();

    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("keeps Tab inside the offer and gives focus back on closing", async () => {
    const user = userEvent.setup();
    render(
      <>
        <button type="button">Send</button>
        <ExitOffer />
      </>,
    );
    screen.getByRole("button", { name: "Send" }).focus();
    leaveThroughTop();
    const dialog = screen.getByRole("dialog", {
      name: "Not ready for a call?",
    });

    const close = within(dialog).getByRole("button", { name: "Close" });
    const watch = within(dialog).getByRole("link", { name: "Watch the demo" });
    const back = within(dialog).getByRole("button", {
      name: "Back to the form",
    });

    for (const next of [watch, back, close, watch]) {
      await user.tab();
      expect(next).toHaveFocus();
    }
    await user.keyboard("{Escape}");

    expect(screen.getByRole("button", { name: "Send" })).toHaveFocus();
  });

  it("brings Tab back into the offer once focus has left it", async () => {
    const user = userEvent.setup();
    render(
      <>
        <a href="/pricing">Pricing</a>
        <ExitOffer />
      </>,
    );
    leaveThroughTop();
    const dialog = screen.getByRole("dialog", {
      name: "Not ready for a call?",
    });
    const close = within(dialog).getByRole("button", { name: "Close" });
    expect(close).toHaveFocus();
    close.blur();

    await user.tab();

    expect(close).toHaveFocus();
  });

  it("never opens while disabled", () => {
    render(<ExitOffer disabled />);

    leaveThroughTop();

    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

import { render, screen, act } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { CopyButton } from "../components/CopyButton";

function stubClipboard(resolves: boolean) {
  const writeText = resolves
    ? vi.fn().mockResolvedValue(undefined)
    : vi.fn().mockRejectedValue(new Error("clipboard denied"));

  Object.defineProperty(navigator, "clipboard", {
    value: { writeText },
    writable: true,
    configurable: true,
  });

  return writeText;
}

describe("CopyButton — copy lifecycle (secure context)", () => {
  beforeEach(() => {
    Object.defineProperty(globalThis, "isSecureContext", {
      value: true,
      writable: true,
      configurable: true,
    });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("renders clipboard icon at rest, swaps to check after click, reverts after 1500ms", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({
      advanceTimers: (ms) => vi.advanceTimersByTime(ms),
    });
    const writeText = stubClipboard(true);

    render(<CopyButton text="hello" />);

    const btn = screen.getByTitle("Copy");
    // eslint-disable-next-line testing-library/no-node-access -- the icon is an svg with no role or name, so no query reaches it
    const clipboardPath = btn.querySelector("path[d*='M15.666']");
    expect(clipboardPath).not.toBeNull();

    await user.click(btn);
    expect(writeText).toHaveBeenCalledWith("hello");

    // eslint-disable-next-line testing-library/no-node-access -- the icon is an svg with no role or name, so no query reaches it
    const checkPath = btn.querySelector("path[d*='m4.5 12.75']");
    expect(checkPath).not.toBeNull();

    act(() => {
      vi.advanceTimersByTime(1500);
    });
    // eslint-disable-next-line testing-library/no-node-access -- the icon is an svg with no role or name, so no query reaches it
    const revertedClipboardPath = btn.querySelector("path[d*='M15.666']");
    expect(revertedClipboardPath).not.toBeNull();
  });
});

describe("CopyButton — onError on writeText rejection", () => {
  beforeEach(() => {
    Object.defineProperty(globalThis, "isSecureContext", {
      value: true,
      writable: true,
      configurable: true,
    });
  });

  it("calls onError when navigator.clipboard.writeText rejects", async () => {
    const user = userEvent.setup();
    stubClipboard(false);
    const onError = vi.fn();

    render(<CopyButton text="hello" onError={onError} />);
    await user.click(screen.getByTitle("Copy"));

    await vi.waitFor(() => expect(onError).toHaveBeenCalledOnce());
  });
});

describe("CopyButton — onError when not in secure context", () => {
  beforeEach(() => {
    Object.defineProperty(globalThis, "isSecureContext", {
      value: false,
      writable: true,
      configurable: true,
    });
  });

  it("calls onError immediately when isSecureContext is false", async () => {
    const user = userEvent.setup();
    const onError = vi.fn();

    render(<CopyButton text="hello" onError={onError} />);
    await user.click(screen.getByTitle("Copy"));

    expect(onError).toHaveBeenCalledOnce();
  });
});

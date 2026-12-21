import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useCopy } from "@/hooks/useCopy";
import { ClipboardProvider } from "../ClipboardProvider";

const clipboardWriteText = vi.fn<() => Promise<void>>();

function installClipboardMock() {
  Object.defineProperty(navigator, "clipboard", {
    configurable: true,
    get: () => ({ writeText: clipboardWriteText }),
  });
}

beforeEach(installClipboardMock);

afterEach(() => {
  Reflect.deleteProperty(navigator, "clipboard");
  vi.clearAllMocks();
});

function setupUser() {
  const user = userEvent.setup();
  installClipboardMock();
  return user;
}

function CopyConsumer({ text = "test-text" }: { text?: string }) {
  const copy = useCopy();
  return (
    <button type="button" onClick={() => copy(text)}>
      Copy
    </button>
  );
}

function renderWithProvider(text?: string) {
  return render(
    <ClipboardProvider>
      <CopyConsumer text={text} />
    </ClipboardProvider>,
  );
}

describe("ClipboardProvider / useCopy", () => {
  describe("throws outside provider", () => {
    it("throws when used outside ClipboardProvider", () => {
      const consoleSpy = vi
        .spyOn(console, "error")
        .mockImplementation(() => {});
      const suppressError = (event: ErrorEvent) => event.preventDefault();
      window.addEventListener("error", suppressError);

      expect(() => render(<CopyConsumer />)).toThrow(
        "useCopy must be used within <ClipboardProvider>",
      );

      window.removeEventListener("error", suppressError);
      consoleSpy.mockRestore();
    });
  });

  describe("secure context", () => {
    beforeEach(() => {
      Object.defineProperty(globalThis, "isSecureContext", {
        configurable: true,
        writable: true,
        value: true,
      });
      clipboardWriteText.mockResolvedValue(undefined);
    });

    it("calls navigator.clipboard.writeText with the given text", async () => {
      const user = setupUser();
      renderWithProvider("hello");
      await user.click(screen.getByRole("button", { name: "Copy" }));
      expect(clipboardWriteText).toHaveBeenCalledWith("hello");
    });

    it("does not open the dialog on successful copy", async () => {
      const user = setupUser();
      renderWithProvider();
      await user.click(screen.getByRole("button", { name: "Copy" }));
      await waitFor(() => expect(clipboardWriteText).toHaveBeenCalled());
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
  });

  describe("insecure context", () => {
    beforeEach(() => {
      Object.defineProperty(globalThis, "isSecureContext", {
        configurable: true,
        writable: true,
        value: false,
      });
    });

    it("does not call clipboard.writeText", async () => {
      const user = setupUser();
      renderWithProvider();
      await user.click(screen.getByRole("button", { name: "Copy" }));
      expect(clipboardWriteText).not.toHaveBeenCalled();
    });

    it("opens the warning dialog", async () => {
      const user = setupUser();
      renderWithProvider();
      await user.click(screen.getByRole("button", { name: "Copy" }));
      expect(screen.getByRole("dialog")).toBeInTheDocument();
      expect(screen.getByText("Copying is not allowed")).toBeInTheDocument();
    });

    it("closes the dialog when OK is clicked", async () => {
      const user = setupUser();
      renderWithProvider();
      await user.click(screen.getByRole("button", { name: "Copy" }));
      expect(screen.getByRole("dialog")).toBeInTheDocument();

      await user.click(screen.getByRole("button", { name: "OK" }));
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });

    it("only opens the dialog once even after multiple copy calls", async () => {
      const user = setupUser();
      renderWithProvider();
      await user.click(screen.getByRole("button", { name: "Copy" }));
      await user.click(screen.getByRole("button", { name: "Copy" }));
      expect(screen.getAllByRole("dialog")).toHaveLength(1);
    });
  });

  describe("clipboard API error", () => {
    beforeEach(() => {
      Object.defineProperty(globalThis, "isSecureContext", {
        configurable: true,
        writable: true,
        value: true,
      });
      clipboardWriteText.mockRejectedValue(new Error("permission denied"));
    });

    it("opens the warning dialog when writeText rejects", async () => {
      const user = setupUser();
      renderWithProvider();
      await user.click(screen.getByRole("button", { name: "Copy" }));
      expect(await screen.findByRole("dialog")).toBeInTheDocument();
    });
  });

  describe("shared dialog across multiple consumers", () => {
    beforeEach(() => {
      Object.defineProperty(globalThis, "isSecureContext", {
        configurable: true,
        writable: true,
        value: false,
      });
    });

    it("uses a single dialog instance for multiple useCopy consumers", async () => {
      const user = setupUser();
      render(
        <ClipboardProvider>
          <CopyConsumer />
          <CopyConsumer />
        </ClipboardProvider>,
      );

      const [btn1] = screen.getAllByRole("button", { name: "Copy" });
      await user.click(btn1);

      expect(screen.getAllByRole("dialog")).toHaveLength(1);
    });
  });
});

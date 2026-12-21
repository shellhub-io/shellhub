import {
  render,
  screen,
  fireEvent,
  waitFor,
  act,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ComponentProps } from "react";
import { describe, it, expect, vi } from "vitest";
import ConfirmDialog from "../ConfirmDialog";
type Overrides = Partial<Omit<ComponentProps<typeof ConfirmDialog>, "icon">>;

function renderDialog(open: boolean, overrides: Overrides = {}) {
  const onClose = overrides.onClose ?? vi.fn();
  const onConfirm = overrides.onConfirm ?? vi.fn();
  const dialog = (more: Overrides) => (
    <ConfirmDialog
      title="Delete item"
      description="Are you sure?"
      {...overrides}
      {...more}
      open={more.open ?? open}
      onClose={onClose}
      onConfirm={onConfirm}
      icon={<svg />}
    />
  );
  const result = render(dialog({}));
  return {
    onClose,
    onConfirm,
    ...result,
    rerenderWith: (more: Overrides) => result.rerender(dialog(more)),
  };
}

describe("ConfirmDialog", () => {
  describe("rendering", () => {
    it("renders nothing when open=false", () => {
      renderDialog(false);
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });

    it("renders the title, the description and any children", () => {
      renderDialog(true, {
        title: "Confirm deletion",
        description: "This cannot be undone.",
        children: <span data-testid="extra-content">extra</span>,
      });
      expect(
        screen.getByRole("heading", { name: "Confirm deletion" }),
      ).toBeInTheDocument();
      expect(screen.getByText("This cannot be undone.")).toBeInTheDocument();
      expect(screen.getByTestId("extra-content")).toBeInTheDocument();
    });
  });

  describe("ARIA", () => {
    it("is described by its description", () => {
      renderDialog(true, { description: "The key stops working." });
      expect(screen.getByRole("dialog")).toHaveAccessibleDescription(
        "The key stops working.",
      );
    });

    it("dialog has aria-labelledby wired to the title element", () => {
      renderDialog(true, { title: "My title" });
      expect(screen.getByRole("dialog")).toHaveAccessibleName("My title");
    });
  });

  describe("buttons", () => {
    it("renders custom confirm and cancel labels", () => {
      renderDialog(true, { confirmLabel: "Delete", cancelLabel: "Go back" });
      expect(
        screen.getByRole("button", { name: "Delete" }),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: "Go back" }),
      ).toBeInTheDocument();
    });
  });

  describe("cancel", () => {
    it("calls onClose when Cancel button is clicked", async () => {
      const user = userEvent.setup();
      const { onClose } = renderDialog(true);

      await user.click(screen.getByRole("button", { name: "Cancel" }));

      expect(onClose).toHaveBeenCalledOnce();
    });

    it("calls onClose when the native cancel event fires (ESC key)", () => {
      const { onClose } = renderDialog(true);

      fireEvent(
        screen.getByRole("dialog"),
        new Event("cancel", { cancelable: true }),
      );

      expect(onClose).toHaveBeenCalledOnce();
    });
  });

  describe("confirm", () => {
    it("calls onConfirm when the confirm button is clicked", async () => {
      const user = userEvent.setup();
      const { onConfirm } = renderDialog(true);

      await user.click(screen.getByRole("button", { name: "Confirm" }));

      expect(onConfirm).toHaveBeenCalledOnce();
    });

    it("disables the confirm button while onConfirm is pending", async () => {
      const user = userEvent.setup();
      let resolve!: () => void;
      const onConfirm = vi.fn(
        () =>
          new Promise<void>((res) => {
            resolve = res;
          }),
      );
      renderDialog(true, { onConfirm });

      await user.click(screen.getByRole("button", { name: "Confirm" }));

      expect(screen.getByRole("button", { name: "Confirm" })).toBeDisabled();

      act(() => {
        resolve();
      });
    });

    it("re-enables the confirm button after onConfirm resolves", async () => {
      const user = userEvent.setup();
      const onConfirm = vi.fn().mockResolvedValue(undefined);
      renderDialog(true, { onConfirm });

      await user.click(screen.getByRole("button", { name: "Confirm" }));

      await waitFor(() =>
        expect(
          screen.getByRole("button", { name: "Confirm" }),
        ).not.toBeDisabled(),
      );
    });

    it("re-enables the confirm button after onConfirm rejects", async () => {
      const user = userEvent.setup();
      const onConfirm = vi.fn().mockRejectedValue(new Error("fail"));
      renderDialog(true, { onConfirm });

      await user.click(screen.getByRole("button", { name: "Confirm" }));

      await waitFor(() =>
        expect(
          screen.getByRole("button", { name: "Confirm" }),
        ).not.toBeDisabled(),
      );
    });

    it.each([{ errorMessage: undefined }, { errorMessage: "" }])(
      "tells the user the action failed when onConfirm rejects and errorMessage is $errorMessage",
      async ({ errorMessage }) => {
        const user = userEvent.setup();
        const onConfirm = vi.fn().mockRejectedValue(new Error("quota"));
        renderDialog(true, { onConfirm, errorMessage });

        await user.click(screen.getByRole("button", { name: "Confirm" }));

        expect(await screen.findByRole("alert")).toHaveTextContent(
          "Something went wrong. Please try again.",
        );
      },
    );

    it("ignores a rejection that settles after the dialog was closed and opened again", async () => {
      const user = userEvent.setup();
      let fail = (_: Error) => {};
      const onConfirm = vi.fn(
        () =>
          new Promise<void>((_, reject) => {
            fail = reject;
          }),
      );
      const { rerenderWith } = renderDialog(true, { onConfirm });

      await user.click(screen.getByRole("button", { name: "Confirm" }));
      rerenderWith({ open: false });
      rerenderWith({ open: true });
      await act(async () => fail(new Error("late")));

      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
      expect(screen.getByRole("button", { name: "Confirm" })).toBeEnabled();
    });

    it("shows the caller's message, not its own, when the caller has one", async () => {
      const user = userEvent.setup();
      const onConfirm = vi.fn().mockRejectedValue(new Error("quota"));
      const { rerenderWith } = renderDialog(true, { onConfirm });

      await user.click(screen.getByRole("button", { name: "Confirm" }));
      await screen.findByRole("alert");
      rerenderWith({ errorMessage: "The namespace still has devices." });

      expect(screen.getByRole("alert")).toHaveTextContent(
        "The namespace still has devices.",
      );
    });

    it("drops the failure when the dialog opens again", async () => {
      const user = userEvent.setup();
      const onConfirm = vi.fn().mockRejectedValue(new Error("quota"));
      const { rerenderWith } = renderDialog(true, { onConfirm });

      await user.click(screen.getByRole("button", { name: "Confirm" }));
      await screen.findByRole("alert");
      rerenderWith({ open: false });
      rerenderWith({ open: true });

      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    });

    it("drops the failure when the user confirms again", async () => {
      const user = userEvent.setup();
      let settle = () => {};
      const onConfirm = vi
        .fn()
        .mockRejectedValueOnce(new Error("quota"))
        .mockImplementationOnce(
          () =>
            new Promise<void>((resolve) => {
              settle = resolve;
            }),
        );
      renderDialog(true, { onConfirm });

      await user.click(screen.getByRole("button", { name: "Confirm" }));
      await screen.findByRole("alert");
      await user.click(screen.getByRole("button", { name: "Confirm" }));

      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
      await act(async () => settle());
    });

    it("disables the confirm button when confirmDisabled=true", () => {
      renderDialog(true, { confirmDisabled: true });
      expect(screen.getByRole("button", { name: "Confirm" })).toBeDisabled();
    });
  });
});

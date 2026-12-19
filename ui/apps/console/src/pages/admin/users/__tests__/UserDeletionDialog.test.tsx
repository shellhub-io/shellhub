import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { server } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import UserDeletionDialog from "../UserDeletionDialog";

vi.mock("@/components/common/BaseDialog", async () => ({
  default: (await import("@/tests/mocks")).MockBaseDialog,
}));

const Wrapper = createTestWrapper();

const deleteSpy = vi.fn();

function setDeleteStatus(status: number) {
  server.use(
    http.delete("*/admin/api/users/:id", ({ params }) => {
      deleteSpy(params.id);
      return HttpResponse.json({}, { status });
    }),
  );
}

beforeEach(() => {
  deleteSpy.mockReset();
  setDeleteStatus(200);
});

function renderDialog(userId: string | undefined) {
  const onClose = vi.fn();
  const onDeleted = vi.fn();
  render(
    <UserDeletionDialog
      open
      onClose={onClose}
      userId={userId}
      onDeleted={onDeleted}
      icon={null}
      title="Remove someone"
      description="They are removed."
      confirmLabel="Remove"
      failureMessage="Could not remove them."
    />,
    { wrapper: Wrapper },
  );
  return { onClose, onDeleted };
}

describe("UserDeletionDialog", () => {
  it("deletes the user, closes, then reports the deletion", async () => {
    const { onClose, onDeleted } = renderDialog("user-abc");

    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: "Remove" }));

    await waitFor(() => expect(onDeleted).toHaveBeenCalledOnce());
    expect(deleteSpy).toHaveBeenCalledWith("user-abc");
    expect(onClose).toHaveBeenCalledOnce();
    expect(onClose.mock.invocationCallOrder[0]).toBeLessThan(
      onDeleted.mock.invocationCallOrder[0],
    );
  });

  it("stays open with the failure message when the delete fails", async () => {
    setDeleteStatus(500);
    const { onClose, onDeleted } = renderDialog("user-1");

    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: "Remove" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Could not remove them.",
    );
    expect(onClose).not.toHaveBeenCalled();
    expect(onDeleted).not.toHaveBeenCalled();
  });

  it("does nothing without a user", async () => {
    const { onClose } = renderDialog(undefined);

    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: "Remove" }));

    expect(deleteSpy).not.toHaveBeenCalled();
    expect(onClose).not.toHaveBeenCalled();
  });
});

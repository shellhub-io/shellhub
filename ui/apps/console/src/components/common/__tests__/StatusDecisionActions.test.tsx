import { describe, it, expect, beforeEach, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useAuthStore } from "@/stores/authStore";
import StatusDecisionActions from "../StatusDecisionActions";

beforeEach(() => {
  useAuthStore.setState({ role: "administrator" });
});

function buttonNames() {
  return screen.queryAllByRole("button").map((b) => b.textContent);
}

describe("StatusDecisionActions", () => {
  it.each([
    ["pending", ["Accept", "Reject"]],
    ["rejected", ["Accept", "Remove"]],
    ["accepted", []],
    [undefined, []],
  ])("offers the decisions for status %s", (status, expected) => {
    render(<StatusDecisionActions status={status} onRequest={vi.fn()} />);

    expect(buttonNames()).toEqual(expected);
  });

  it.each([
    ["pending", "Accept", "accept"],
    ["pending", "Reject", "reject"],
    ["rejected", "Accept", "accept"],
    ["rejected", "Remove", "remove"],
  ])("requests %s %s as the %s operation", async (status, label, operation) => {
    const user = userEvent.setup();
    const onRequest = vi.fn();
    render(<StatusDecisionActions status={status} onRequest={onRequest} />);

    await user.click(screen.getByRole("button", { name: label }));

    expect(onRequest).toHaveBeenCalledExactlyOnceWith(operation);
  });

  it("blocks the decisions for a role without the permissions", () => {
    useAuthStore.setState({ role: "observer" });
    render(<StatusDecisionActions status="rejected" onRequest={vi.fn()} />);

    for (const name of ["Accept", "Remove"]) {
      expect(
        screen.getByRole("button", { name }).closest("[aria-disabled]"),
      ).not.toBeNull();
    }
  });

  it("guards Accept and Remove with their own permissions", async () => {
    useAuthStore.setState({ role: "operator" });
    const user = userEvent.setup();
    const onRequest = vi.fn();
    render(<StatusDecisionActions status="rejected" onRequest={onRequest} />);

    await user.click(screen.getByRole("button", { name: "Accept" }));

    expect(onRequest).toHaveBeenCalledExactlyOnceWith("accept");
    expect(
      screen.getByRole("button", { name: "Remove" }).closest("[aria-disabled]"),
    ).toHaveAttribute("aria-disabled", "true");
  });

  it("does not move focus from Reject to Remove when a pending item is rejected", async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <StatusDecisionActions status="pending" onRequest={vi.fn()} />,
    );
    await user.click(screen.getByRole("button", { name: "Reject" }));
    expect(screen.getByRole("button", { name: "Reject" })).toHaveFocus();

    rerender(<StatusDecisionActions status="rejected" onRequest={vi.fn()} />);

    expect(screen.getByRole("button", { name: "Remove" })).not.toHaveFocus();
    expect(document.body).toHaveFocus();
  });
});

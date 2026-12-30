import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { SshIdentity } from "@/client";
import { mockSshIdentity } from "@/tests/factories";
import { createTestWrapper } from "@/tests/wrapper";
import IdentityTable from "../IdentityTable";

function renderTable(identity: SshIdentity, open?: () => void) {
  render(
    <IdentityTable
      identities={[identity]}
      isCurrentBrowser={() => false}
      onOpen={() => open}
      actions={() => null}
    />,
    { wrapper: createTestWrapper({ initialEntries: ["/ssh-identities"] }) },
  );
}

describe("IdentityTable", () => {
  it("opens a key the caller can edit from its owner's name", async () => {
    const user = userEvent.setup();
    const open = vi.fn();
    renderTable(mockSshIdentity(), open);
    await user.click(screen.getByRole("button", { name: "admin@example.com" }));
    expect(open).toHaveBeenCalledOnce();
  });

  it("offers no way to open a key of somebody else", () => {
    renderTable(mockSshIdentity());
    expect(
      screen.queryByRole("button", { name: "admin@example.com" }),
    ).not.toBeInTheDocument();
    expect(screen.getByText("admin@example.com")).toBeInTheDocument();
  });

  it("says why a key no longer works", () => {
    renderTable(mockSshIdentity({ expires_at: "2024-02-01T00:00:00Z" }));
    expect(
      screen.getByText("No longer works: it expired."),
    ).toBeInTheDocument();
  });
});

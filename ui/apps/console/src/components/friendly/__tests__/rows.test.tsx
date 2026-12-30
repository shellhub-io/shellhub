import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { Session, SshIdentity } from "@/client";
import { mockSession, mockSshIdentity } from "@/tests/factories";
import { createTestWrapper } from "@/tests/wrapper";
import IdentityRow from "../IdentityRow";
import SessionRow from "../SessionRow";

function renderSession(overrides: Partial<Session>) {
  return render(
    <ul>
      <SessionRow
        session={mockSession(overrides)}
        principalName={() => "ana@test.com"}
      />
    </ul>,
    { wrapper: createTestWrapper({ initialEntries: ["/sessions"] }) },
  );
}

function renderIdentity(overrides: Partial<SshIdentity>) {
  return render(
    <ul>
      <IdentityRow
        identity={mockSshIdentity(overrides)}
        currentBrowser={false}
        actions={null}
      />
    </ul>,
    { wrapper: createTestWrapper({ initialEntries: ["/ssh-identities"] }) },
  );
}

describe("SessionRow", () => {
  it("names the login apart from the person who used it", () => {
    renderSession({ principal: { kind: "user", id: "ana" } });
    expect(screen.getByRole("link")).toHaveTextContent(
      "ana@test.com opened a terminal on my-device as root",
    );
  });

  it("takes the login for the actor when the session has no principal", () => {
    renderSession({ principal: undefined });
    expect(screen.getByRole("link")).toHaveTextContent(
      /^root opened a terminal on my-device$/,
    );
  });

  it("keeps the AI client and what it wanted", () => {
    renderSession({ client_name: "Claude", intent: "read the logs" });
    expect(screen.getByRole("listitem")).toHaveTextContent(
      "Through Claude: read the logs",
    );
  });

  it("claims no duration for a session that never got in", () => {
    renderSession({ authenticated: false });
    const row = screen.getByRole("listitem");
    expect(row).toHaveTextContent("Did not get in.");
    expect(row).not.toHaveTextContent("Lasted");
  });
});

describe("IdentityRow", () => {
  it("tells whose key it is and that it was never used", () => {
    renderIdentity({ source: "cli" });
    const row = screen.getByRole("listitem");
    expect(row).toHaveTextContent(
      "admin@example.com signs in with a command line key",
    );
    expect(row).toHaveTextContent("Never used · Never expires");
  });

  it.each<[string, Partial<SshIdentity>]>([
    ["it expired", { expires_at: "2024-02-01T00:00:00Z" }],
    ["it was good for one session", { consumed_at: "2024-02-01T00:00:00Z" }],
  ])("says a key no longer works because %s", (reason, overrides) => {
    renderIdentity(overrides);
    expect(screen.getByRole("listitem")).toHaveTextContent(
      `No longer works: ${reason}.`,
    );
  });
});

import { describe, it, expect } from "vitest";
import type { AccessPolicy, ApiKey } from "@/client";
import { mcpReach } from "../mcpReach";

const KEY_ID = "c629572a-b643-4301-90fe-4572b00d007e";

function connection(role: string): ApiKey {
  return {
    id: KEY_ID,
    name: "claude",
    role,
    type: "mcp",
    tenant_id: "00000000-0000-4000-0000-000000000000",
    expires_in: 0,
    created_at: "2024-01-01T00:00:00Z",
    updated_at: "2024-01-01T00:00:00Z",
  };
}

function policy(overrides: Partial<AccessPolicy>): AccessPolicy {
  return {
    id: "p1",
    name: "claude-access",
    subject: { type: "api-key", value: KEY_ID },
    filter: { all: true, tags: [] },
    logins: ["deploy"],
    source_ip: [],
    action: "allow",
    require_reauth: false,
    ...overrides,
  } as AccessPolicy;
}

describe("mcpReach", () => {
  it("calls an observer key read-only whatever the policies say", () => {
    expect(mcpReach(connection("observer"), [policy({})])).toEqual({
      kind: "read-only",
    });
  });

  it("says a key that may run commands but has no policy reaches nothing", () => {
    expect(mcpReach(connection("operator"), [])).toEqual({ kind: "none" });
  });

  it("ignores policies naming someone else, roles, or denying", () => {
    const policies = [
      policy({ subject: { type: "api-key", value: "another-key" } }),
      policy({ subject: { type: "all-members", value: "" } }),
      policy({ action: "deny" }),
    ];

    expect(mcpReach(connection("operator"), policies)).toEqual({
      kind: "none",
    });
  });

  it("describes the devices and logins each grant reaches", () => {
    const policies = [
      policy({ logins: ["deploy", "readonly"] }),
      policy({
        filter: {
          all: false,
          tags: [{ name: "prod" }, { name: "edge" }],
        } as AccessPolicy["filter"],
        logins: ["*"],
      }),
    ];

    expect(mcpReach(connection("administrator"), policies)).toEqual({
      kind: "grants",
      summary:
        "any device as deploy, readonly; devices tagged prod, edge as any login",
    });
  });
});

import { describe, it, expect } from "vitest";
import type { AccessPolicy, ApiKey } from "@/client";
import { connectionRole, describeAbilities } from "../connectionAbilities";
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
  it("shows nothing for a key with no SSH key, whatever its role and policies", () => {
    expect(mcpReach(connection("administrator"), [policy({})], false)).toEqual({
      kind: "no-commands",
    });
  });

  it("says a key with an SSH key but no policy reaches nothing", () => {
    expect(mcpReach(connection("observer"), [], true)).toEqual({ kind: "none" });
  });

  it("ignores policies naming someone else, roles, or denying", () => {
    const policies = [
      policy({ subject: { type: "api-key", value: "another-key" } }),
      policy({ subject: { type: "all-members", value: "" } }),
      policy({ action: "deny" }),
    ];

    expect(mcpReach(connection("observer"), policies, true)).toEqual({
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

    expect(mcpReach(connection("observer"), policies, true)).toEqual({
      kind: "grants",
      summary:
        "any device as deploy, readonly; devices tagged prod, edge as any login",
    });
  });
});

describe("describeAbilities", () => {
  it.each([
    ["observer", false, "Reads the fleet"],
    ["administrator", false, "Reads and manages the fleet"],
    ["observer", true, "Reads the fleet and runs commands"],
    ["administrator", true, "Reads and manages the fleet, and runs commands"],
  ])("describes a %s key that runs commands: %s", (role, runs, words) => {
    expect(describeAbilities(role, runs, false)).toBe(words);
  });

  it("says no connection runs commands in a legacy namespace", () => {
    expect(describeAbilities("administrator", true, true)).toBe(
      "Reads and manages the fleet",
    );
  });
});

describe("connectionRole", () => {
  it.each([
    [false, "observer"],
    [true, "administrator"],
  ])("mints a key that manages the fleet (%s) as %s", (manage, role) => {
    expect(connectionRole(manage)).toBe(role);
  });
});

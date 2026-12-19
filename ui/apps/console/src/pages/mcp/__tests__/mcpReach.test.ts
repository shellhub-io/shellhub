import { describe, it, expect } from "vitest";
import type { AccessPolicy, ApiKey } from "@/client";
import { mockAccessPolicy, mockApiKey, mockTag } from "@/tests/factories";
import { connectionRole, describeAbilities } from "../connectionAbilities";
import { mcpReach, runsCommands } from "../mcpReach";

const KEY_ID = "c629572a-b643-4301-90fe-4572b00d007e";

function connection(role: string): ApiKey {
  return mockApiKey({ id: KEY_ID, role });
}

function policy(overrides: Partial<AccessPolicy>): AccessPolicy {
  return mockAccessPolicy({
    name: "claude-access",
    subject: { type: "api-key", value: KEY_ID },
    logins: ["deploy"],
    ...overrides,
  });
}

describe("mcpReach", () => {
  it("shows nothing for a connection that does not run commands, whatever its role", () => {
    expect(mcpReach(connection("administrator"), [], false)).toEqual({
      kind: "no-commands",
    });
  });

  it("says a connection that runs commands but no policy reaches runs nowhere", () => {
    expect(mcpReach(connection("observer"), [], true)).toEqual({
      kind: "none",
    });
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
          tags: [mockTag({ name: "prod" }), mockTag({ name: "edge" })],
        },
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
    expect(describeAbilities(role, runs)).toBe(words);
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

describe("runsCommands", () => {
  it("counts a connection allowed by a policy before its AI client has asked for a key", () => {
    expect(runsCommands(connection("observer"), [policy({})], 0)).toBe(true);
  });

  it("counts a connection that holds an SSH key", () => {
    expect(runsCommands(connection("observer"), [], 1)).toBe(true);
  });

  it("does not count one with neither, whatever its role", () => {
    expect(
      runsCommands(
        connection("administrator"),
        [policy({ action: "deny" })],
        0,
      ),
    ).toBe(false);
  });
});

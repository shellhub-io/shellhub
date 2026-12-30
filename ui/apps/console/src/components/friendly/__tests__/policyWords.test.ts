import { describe, expect, it } from "vitest";
import type { AccessPolicy } from "@/client";
import { mockAccessPolicy, mockTag } from "@/tests/factories";
import { policyConditions, policyWords } from "../policyWords";

const names = {
  memberEmail: (id: string) => (id === "ana" ? "ana@test.com" : undefined),
  apiKeyName: (id: string) => (id === "ci" ? "deploy-bot" : undefined),
};

function sentence(overrides: Partial<AccessPolicy>): string {
  const words = policyWords(
    mockAccessPolicy({
      action: "allow",
      filter: { all: true, tags: [] },
      logins: ["*"],
      ...overrides,
    }),
    names,
  );
  return `${words.who} ${words.can} ${words.where} as ${words.as}`;
}

describe("policyWords", () => {
  it.each<[string, Partial<AccessPolicy>]>([
    [
      "Everyone in the namespace can log in to every device as any user",
      { subject: { type: "all-members", value: "" } },
    ],
    [
      "Nobody in the namespace can log in to any device as root",
      {
        subject: { type: "all-members", value: "" },
        action: "deny",
        logins: ["root"],
      },
    ],
    [
      "Nobody with the operator role can log in to any device as any user",
      { subject: { type: "role", value: "operator" }, action: "deny" },
    ],
    [
      "ana@test.com cannot log in to any device as any user",
      { subject: { type: "user", value: "ana" }, action: "deny" },
    ],
    [
      "The API key deploy-bot can log in to devices tagged web or db as root or deploy",
      {
        subject: { type: "api-key", value: "ci" },
        filter: {
          all: false,
          tags: [mockTag({ name: "web" }), mockTag({ name: "db" })],
        },
        logins: ["root", "deploy"],
      },
    ],
  ])("says %s", (words, overrides) => {
    expect(sentence(overrides)).toBe(words);
  });
});

describe("policyConditions", () => {
  it.each([
    [null, "Asks to confirm every time"],
    [900, "Asks to confirm again after 15 minutes"],
    [3600, "Asks to confirm again after 1 hour"],
    [172800, "Asks to confirm again after 2 days"],
  ])("with a period of %s says %s", (reauth_period, words) => {
    expect(
      policyConditions(
        mockAccessPolicy({
          filter: { all: true, tags: [] },
          source_ip: [],
          require_reauth: true,
          reauth_period,
        }),
      ),
    ).toEqual([words]);
  });

  it("warns that a policy naming no tag reaches no device", () => {
    expect(
      policyConditions(
        mockAccessPolicy({
          filter: { all: false, tags: [] },
          source_ip: [],
          require_reauth: false,
        }),
      ),
    ).toEqual(["Reaches no device: it names no tag."]);
  });
});

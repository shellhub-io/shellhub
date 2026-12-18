import { describe, it, expect } from "vitest";
import { REGISTER_MCP_DEFAULTS, registerMcpSchema } from "../registerMcpSchema";

describe("registerMcpSchema", () => {
  const tagged = (tags: string[]) =>
    registerMcpSchema.safeParse({
      ...REGISTER_MCP_DEFAULTS,
      name: "claude",
      run: true,
      logins: "deploy",
      reach: "tags",
      tags,
    });

  it("takes up to 16 tags, the most an access policy holds", () => {
    expect(tagged(Array.from({ length: 16 }, (_, i) => `t${i}`)).success).toBe(true);
  });

  it("refuses a 17th tag before the key is created", () => {
    const result = tagged(Array.from({ length: 17 }, (_, i) => `t${i}`));

    expect(result.success).toBe(false);
    expect(result.error?.issues.map((issue) => issue.path)).toContainEqual([
      "tags",
    ]);
  });

  const running = (logins: string) =>
    registerMcpSchema.safeParse({
      ...REGISTER_MCP_DEFAULTS,
      name: "claude",
      run: true,
      logins,
    });

  it("refuses a login longer than an access policy takes", () => {
    expect(running("a".repeat(33)).success).toBe(false);
  });

  it("refuses more logins than an access policy takes", () => {
    const logins = Array.from({ length: 33 }, (_, i) => `user${i}`).join(",");

    expect(running(logins).success).toBe(false);
  });

  it("takes 32 logins of 32 characters", () => {
    const logins = Array.from({ length: 32 }, (_, i) =>
      `${i}`.padStart(32, "u"),
    ).join(",");

    expect(running(logins).success).toBe(true);
  });
});

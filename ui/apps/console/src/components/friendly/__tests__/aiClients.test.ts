import { describe, expect, it } from "vitest";
import { mockSession } from "@/tests/factories";
import { aiClientOf } from "../aiClients";

describe("aiClientOf", () => {
  it.each([
    ["Claude Code", "Claude Code"],
    ["Claude Code (shellhub)", "Claude Code"],
    ["Claude", "Claude"],
    ["codex", "Codex"],
    ["Gemini CLI MCP Client", "Gemini"],
  ])("knows %s", (registered, name) => {
    expect(aiClientOf(mockSession({ client_name: registered }))?.name).toBe(
      name,
    );
  });

  it.each(["", "Claudette", "Zedd", "My Claude", "Acme Agent"])(
    "has no logo for %j",
    (registered) => {
      expect(
        aiClientOf(mockSession({ client_name: registered })),
      ).toBeUndefined();
    },
  );
});

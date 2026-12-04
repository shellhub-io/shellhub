import { describe, it, expect } from "vitest";
import { MCP_CLIENTS } from "../mcpClients";

const URL = "https://shellhub.example.com/mcp";
const KEY = "2f6a1d8e-5b0c-4e77-9a3f-0c1d2e3f4a5b";

function client(key: string) {
  const found = MCP_CLIENTS.find((c) => c.key === key);
  if (!found) throw new Error(`no client ${key}`);
  return found;
}

describe("MCP client configuration", () => {
  it("writes Codex's config as TOML carrying the key header", () => {
    expect(client("codex").config(URL, KEY)).toBe(
      [
        "[mcp_servers.shellhub]",
        `url = "${URL}"`,
        `http_headers = { "X-Api-Key" = "${KEY}" }`,
      ].join("\n"),
    );
  });

  it("sets Claude Code up through the plugin, giving what Claude Code asks for", () => {
    const claude = client("claude-code");

    expect(claude.command?.(URL, KEY)).toBe(
      "/plugin install shellhub --marketplace shellhub-io/claude-plugin",
    );
    expect(claude.config(URL, KEY).split("\n")).toEqual([
      "ShellHub address    https://shellhub.example.com",
      `MCP connection key  ${KEY}`,
    ]);
    expect(claude.configFile).toBe("When Claude Code asks");
  });

  it("offers no other command that would register a server without the key", () => {
    for (const c of MCP_CLIENTS.filter((c) => c.key !== "claude-code")) {
      const command = c.command?.(URL, KEY);
      if (command) expect(command).toContain(KEY);
    }
  });

  it.each(
    MCP_CLIENTS.filter((c) => c.configFile?.endsWith(".json")).map((c) => [
      c.label,
      c,
    ]),
  )("writes %s's config as JSON carrying the key", (_, c) => {
    const text = c.config(URL, KEY);

    expect(() => JSON.parse(text) as unknown).not.toThrow();
    expect(text).toContain(KEY);
  });
});

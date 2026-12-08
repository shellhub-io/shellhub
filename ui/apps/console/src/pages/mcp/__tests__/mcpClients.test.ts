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
    expect(client("codex").config?.(URL, KEY)).toBe(
      [
        "[mcp_servers.shellhub]",
        `url = "${URL}"`,
        `http_headers = { "X-Api-Key" = "${KEY}" }`,
      ].join("\n"),
    );
  });

  it("installs Claude Code's plugin with the address and key already filled in", () => {
    const claude = client("claude-code");

    expect(claude.command?.(URL, KEY)).toBe(
      [
        "claude plugin install shellhub --marketplace shellhub-io/claude-plugin \\",
        "  --config server=https://shellhub.example.com \\",
        `  --config api_key=${KEY}`,
      ].join("\n"),
    );
    expect(claude.configFile).toBeUndefined();
  });

  it.each([
    [
      "cursor",
      {
        mcpServers: {
          shellhub: { type: "http", url: URL, headers: { "X-Api-Key": KEY } },
        },
      },
    ],
    [
      "vscode",
      {
        servers: {
          shellhub: { type: "http", url: URL, headers: { "X-Api-Key": KEY } },
        },
      },
    ],
    [
      "claude-desktop",
      {
        mcpServers: {
          shellhub: {
            command: "npx",
            args: ["-y", "mcp-remote", URL, "--header", `X-Api-Key: ${KEY}`],
          },
        },
      },
    ],
  ])("writes %s's config as JSON carrying the key header", (key, expected) => {
    expect(JSON.parse(client(key).config?.(URL, KEY) ?? "")).toEqual(expected);
  });
});

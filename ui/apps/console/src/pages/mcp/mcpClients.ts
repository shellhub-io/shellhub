/** Stands in for the key in a connection's setup, since the key is readable only once, when it is created. */
export const KEY_PLACEHOLDER = "<your-api-key>";

/**
 * How one AI client is configured to reach the ShellHub MCP endpoint: guidance above the snippet,
 * the file the snippet goes in, a command to run and where it is typed, and a one-click install
 * link the panel offers only with a real key.
 */
export interface McpClient {
  key: string;
  label: string;
  hint?: string;
  configFile?: string;
  docsUrl?: string;
  config: (url: string, apiKey: string) => string;
  command?: (url: string, apiKey: string) => string;
  commandLabel?: string;
  deepLink?: (url: string, apiKey: string) => string;
}

const httpServer = (url: string, apiKey: string) => ({
  type: "http",
  url,
  headers: { "X-Api-Key": apiKey },
});

const json = (value: unknown) => JSON.stringify(value, null, 2);

/** The clients the page offers a ready-made configuration for. */
export const MCP_CLIENTS: McpClient[] = [
  {
    key: "claude-code",
    label: "Claude Code",
    hint: "Install the ShellHub plugin from inside Claude Code, then set these two variables in the shell Claude Code starts from. The plugin wires the MCP server and brings skills for diagnosing and finding devices.",
    configFile: "Shell environment",
    docsUrl: "https://github.com/shellhub-io/claude-plugin",
    config: (url, apiKey) =>
      [
        `export SHELLHUB_SERVER=${JSON.stringify(new URL(url).origin)}`,
        `export SHELLHUB_API_KEY=${JSON.stringify(apiKey)}`,
      ].join("\n"),
    command: () =>
      [
        "/plugin marketplace add shellhub-io/claude-plugin",
        "/plugin install shellhub",
      ].join("\n"),
    commandLabel: "Inside Claude Code",
  },
  {
    key: "codex",
    label: "Codex",
    hint: "Paste this entry into ~/.codex/config.toml. Codex's command line cannot set the key header, so the file is the way in.",
    configFile: "~/.codex/config.toml",
    docsUrl: "https://developers.openai.com/codex/mcp/",
    config: (url, apiKey) =>
      [
        "[mcp_servers.shellhub]",
        `url = ${JSON.stringify(url)}`,
        `http_headers = { "X-Api-Key" = ${JSON.stringify(apiKey)} }`,
      ].join("\n"),
  },
  {
    key: "cursor",
    label: "Cursor",
    hint: "Install in one click, or add the entry to .cursor/mcp.json in your project.",
    configFile: ".cursor/mcp.json",
    docsUrl: "https://docs.cursor.com/context/mcp",
    config: (url, apiKey) =>
      json({ mcpServers: { shellhub: httpServer(url, apiKey) } }),
    deepLink: (url, apiKey) => {
      const config = { url, headers: { "X-Api-Key": apiKey } };
      const encoded = btoa(JSON.stringify(config));
      return `cursor://anysphere.cursor-deeplink/mcp/install?name=shellhub&config=${encodeURIComponent(encoded)}`;
    },
  },
  {
    key: "vscode",
    label: "VS Code",
    hint: "Install in one click, or add the entry to .vscode/mcp.json in your workspace.",
    configFile: ".vscode/mcp.json",
    docsUrl: "https://code.visualstudio.com/docs/copilot/chat/mcp-servers",
    config: (url, apiKey) =>
      json({ servers: { shellhub: httpServer(url, apiKey) } }),
    deepLink: (url, apiKey) => {
      const config = { name: "shellhub", ...httpServer(url, apiKey) };
      return `vscode:mcp/install?${encodeURIComponent(JSON.stringify(config))}`;
    },
  },
  {
    key: "claude-desktop",
    label: "Claude Desktop",
    hint: "Claude Desktop reaches remote HTTP servers through the mcp-remote proxy. Add this to claude_desktop_config.json.",
    configFile: "claude_desktop_config.json",
    docsUrl: "https://modelcontextprotocol.io/quickstart/user",
    config: (url, apiKey) =>
      json({
        mcpServers: {
          shellhub: {
            command: "npx",
            args: ["-y", "mcp-remote", url, "--header", `X-Api-Key: ${apiKey}`],
          },
        },
      }),
  },
];

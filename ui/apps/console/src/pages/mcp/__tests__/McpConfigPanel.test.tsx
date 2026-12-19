import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, it, expect } from "vitest";
import { ClipboardProvider } from "@/components/common/ClipboardProvider";
import { createTestWrapper } from "@/tests/wrapper";
import McpConfigPanel from "../McpConfigPanel";

function renderPanel() {
  return render(
    <ClipboardProvider>
      <McpConfigPanel />
    </ClipboardProvider>,
    { wrapper: createTestWrapper() },
  );
}

describe("McpConfigPanel", () => {
  it("sets Claude Code up with one terminal command carrying the address and key", () => {
    renderPanel();

    expect(
      screen.getByText(/^claude plugin install shellhub /),
    ).toHaveTextContent("--config api_key=<your-api-key>");
    expect(screen.getByText("Terminal")).toBeInTheDocument();
    expect(screen.queryByText(/export /)).not.toBeInTheDocument();
  });

  it("tells a connection that runs commands its AI client asks for its own key, and shows no ssh command", () => {
    render(
      <ClipboardProvider>
        <McpConfigPanel runsCommands />
      </ClipboardProvider>,
      { wrapper: createTestWrapper() },
    );

    expect(screen.getByText(/creates its own SSH key/i)).toBeInTheDocument();
    expect(screen.queryByText(/^ssh /)).not.toBeInTheDocument();
  });

  it.each([
    ["Codex", "~/.codex/config.toml"],
    ["Cursor", ".cursor/mcp.json"],
    ["VS Code", ".vscode/mcp.json"],
    ["Claude Desktop", "claude_desktop_config.json"],
  ])(
    "gives %s its config file with the key placeholder and no install link",
    async (label, configFile) => {
      const user = userEvent.setup();
      renderPanel();

      await user.click(screen.getByRole("button", { name: label }));

      expect(screen.getByText(configFile)).toBeInTheDocument();
      expect(screen.getByText(/<your-api-key>/)).toBeInTheDocument();
      expect(
        screen.queryByRole("link", { name: `Add to ${label}` }),
      ).not.toBeInTheDocument();
      expect(
        screen.queryByText(/claude plugin install/),
      ).not.toBeInTheDocument();
    },
  );
});

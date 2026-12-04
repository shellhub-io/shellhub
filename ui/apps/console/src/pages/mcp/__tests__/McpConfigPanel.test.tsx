import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import McpConfigPanel from "../McpConfigPanel";
import { ClipboardProvider } from "@/components/common/ClipboardProvider";

function renderPanel() {
  return render(
    <ClipboardProvider>
      <McpConfigPanel />
    </ClipboardProvider>,
  );
}

describe("McpConfigPanel", () => {
  it("sets Claude Code up through the plugin, with what to answer when it asks", () => {
    renderPanel();

    expect(
      screen.getByText(
        "/plugin install shellhub --marketplace shellhub-io/claude-plugin",
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("Inside Claude Code")).toBeInTheDocument();
    expect(screen.getByText("When Claude Code asks")).toBeInTheDocument();
    expect(
      screen.getByText(/MCP connection key\s+<your-api-key>/),
    ).toBeInTheDocument();
    expect(screen.queryByText(/export /)).not.toBeInTheDocument();
  });

  it("gives Codex its config file with the key placeholder and no plugin", async () => {
    const user = userEvent.setup();
    renderPanel();

    await user.click(screen.getByRole("button", { name: "Codex" }));

    expect(screen.getByText("~/.codex/config.toml")).toBeInTheDocument();
    expect(
      screen.getByText(/"X-Api-Key" = "<your-api-key>"/),
    ).toBeInTheDocument();
    expect(screen.queryByText(/\/plugin install/)).not.toBeInTheDocument();
  });
});

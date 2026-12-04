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
  it("sets Claude Code up through the plugin, typed inside Claude Code, with the key in the environment", () => {
    renderPanel();

    expect(
      screen.getByText(/\/plugin marketplace add shellhub-io\/claude-plugin/),
    ).toBeInTheDocument();
    expect(screen.getByText(/\/plugin install shellhub/)).toBeInTheDocument();
    expect(screen.getByText("Inside Claude Code")).toBeInTheDocument();
    expect(
      screen.getByText(/export SHELLHUB_API_KEY="<your-api-key>"/),
    ).toBeInTheDocument();
    expect(screen.getByText(/export SHELLHUB_SERVER=/)).toBeInTheDocument();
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

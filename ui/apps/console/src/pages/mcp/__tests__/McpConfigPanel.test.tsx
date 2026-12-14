import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import McpConfigPanel from "../McpConfigPanel";
import { ClipboardProvider } from "@/components/common/ClipboardProvider";
import { createTestWrapper } from "@/tests/wrapper";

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

  it("tells a connection that runs commands where to keep its key, and shows no ssh command", () => {
    render(
      <ClipboardProvider>
        <McpConfigPanel ssh={{ name: "claude" }} />
      </ClipboardProvider>,
      { wrapper: createTestWrapper() },
    );

    expect(screen.getByText("~/.ssh/claude")).toBeInTheDocument();
    expect(screen.queryByText(/^ssh /)).not.toBeInTheDocument();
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

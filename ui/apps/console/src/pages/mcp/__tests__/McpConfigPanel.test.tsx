import { describe, it, expect } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import McpConfigPanel from "../McpConfigPanel";
import { ClipboardProvider } from "@/components/common/ClipboardProvider";
import { server } from "@/tests/msw";
import { mockNamespace } from "@/tests/factories";
import { seedAuthStore } from "@/tests/seedAuthStore";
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

  it("gives a connection that runs commands an SSH host entry for its own key", () => {
    server.use(
      http.get("*/info", () =>
        HttpResponse.json({ endpoints: { ssh: "gw.example.com:2222" } }),
      ),
      http.get("*/api/namespaces/:tenant", () =>
        HttpResponse.json(mockNamespace({ name: "acme" })),
      ),
    );
    seedAuthStore({ tenant: "tenant-456" });

    render(
      <ClipboardProvider>
        <McpConfigPanel ssh={{ name: "claude", login: "deploy" }} />
      </ClipboardProvider>,
      { wrapper: createTestWrapper() },
    );

    return waitFor(() => {
      expect(screen.getByText("~/.ssh/config")).toBeInTheDocument();
      expect(
        screen.getByText(
          (_, el) =>
            el?.tagName === "PRE" &&
            el.textContent ===
              "Host shellhub-claude\n  HostName gw.example.com\n  Port 2222\n  IdentityFile ~/.ssh/claude\n  IdentitiesOnly yes",
        ),
      ).toBeInTheDocument();
      expect(
        screen.getByText("ssh deploy@acme.<device>@shellhub-claude"),
      ).toBeInTheDocument();
    });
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

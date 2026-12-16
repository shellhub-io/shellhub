import { beforeEach, describe, expect, it } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server, jsonWithTotal } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import { mockNamespace } from "@/tests/factories";
import { seedAuthStore } from "@/tests/seedAuthStore";
import type { McpOAuthGrant } from "@/client";
import AccountConnectedApps from "../AccountConnectedApps";

function grant(overrides: Partial<McpOAuthGrant> = {}): McpOAuthGrant {
  return {
    id: "grant-1",
    client_id: "https://claude.ai/oauth/mcp-oauth-client-metadata",
    client_name: "Claude",
    client_uri: "https://claude.ai",
    client_host: "claude.ai",
    namespaces: ["tenant-dev", "tenant-prod"],
    signed_in_at: "2026-12-15T10:00:00Z",
    created_at: "2026-12-15T10:00:00Z",
    last_used_at: "2026-12-15T11:00:00Z",
    expires_at: "2027-01-14T10:00:00Z",
    ...overrides,
  };
}

function renderPage() {
  return render(<AccountConnectedApps />, { wrapper: createTestWrapper() });
}

beforeEach(() => {
  seedAuthStore();
  server.use(
    http.get("*/api/namespaces", () =>
      jsonWithTotal([
        mockNamespace({ name: "dev", tenant_id: "tenant-dev" }),
        mockNamespace({ name: "prod", tenant_id: "tenant-prod" }),
      ]),
    ),
  );
});

describe("AccountConnectedApps", () => {
  it("lists each connected client with its host and the namespaces it acts in", async () => {
    server.use(
      http.get("*/api/oauth/grants", () => HttpResponse.json([grant()])),
    );
    renderPage();

    const row = await screen.findByRole("listitem");
    expect(within(row).getByText("Claude").tagName).toBe("BDI");
    expect(within(row).getByText("claude.ai")).toBeInTheDocument();
    expect(within(row).getByText("dev, prod")).toBeInTheDocument();
  });

  it("says when no client is connected", async () => {
    server.use(http.get("*/api/oauth/grants", () => HttpResponse.json([])));
    renderPage();

    expect(
      await screen.findByText(/no ai client is connected/i),
    ).toBeInTheDocument();
  });

  it("says when a client could not be disconnected", async () => {
    const user = userEvent.setup();
    server.use(
      http.get("*/api/oauth/grants", () => HttpResponse.json([grant()])),
      http.delete("*/api/oauth/grants/:id", () =>
        HttpResponse.json(
          { message: "internal server error" },
          { status: 500 },
        ),
      ),
    );
    renderPage();

    await user.click(
      await screen.findByRole("button", { name: "Disconnect \u2068Claude\u2069" }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("button", { name: "Disconnect" }),
    );

    expect(
      await within(dialog).findByText(/failed to disconnect/i),
    ).toBeInTheDocument();
  });

  it("disconnects a client after confirming", async () => {
    const user = userEvent.setup();
    let grants = [grant()];
    let revoked = "";
    server.use(
      http.get("*/api/oauth/grants", () => HttpResponse.json(grants)),
      http.delete("*/api/oauth/grants/:id", ({ params }) => {
        revoked = String(params.id);
        grants = [];
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderPage();

    await user.click(
      await screen.findByRole("button", { name: "Disconnect \u2068Claude\u2069" }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("button", { name: "Disconnect" }),
    );

    await waitFor(() => expect(revoked).toBe("grant-1"));
    expect(
      await screen.findByText(/no ai client is connected/i),
    ).toBeInTheDocument();
  });
});

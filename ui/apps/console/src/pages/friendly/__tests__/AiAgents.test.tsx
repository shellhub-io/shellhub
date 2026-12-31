import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import type { AccessPolicy, ApiKey } from "@/client";
import { ClipboardProvider } from "@/components/common/ClipboardProvider";
import { mockAccessPolicy, mockApiKey, mockNamespace } from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import Team from "../Team";

const claude = mockApiKey({ name: "claude-code" });

let agents: ApiKey[] = [];
let policies: AccessPolicy[] = [];

function renderAgents() {
  render(
    <ClipboardProvider>
      <Team />
    </ClipboardProvider>,
    { wrapper: createTestWrapper({ initialEntries: ["/team?tab=ai-agents"] }) },
  );
  return userEvent.setup();
}

async function openAdd() {
  const user = renderAgents();
  await user.click(await screen.findByRole("button", { name: "Add AI agent" }));
  return user;
}

beforeEach(() => {
  agents = [];
  policies = [];
  seedAuthStore({ role: "owner" });
  const namespace = mockNamespace();
  server.use(
    http.get("*/info", () => HttpResponse.json({})),
    http.get("*/api/namespaces/:tenant/members", () => jsonWithTotal([])),
    http.get("*/api/namespaces/:tenant/invitations", () => jsonWithTotal([])),
    http.get("*/api/namespaces/api-key", () => jsonWithTotal(agents)),
    http.get("*/api/namespaces/api-key/:name/ssh-identities", () =>
      HttpResponse.json([]),
    ),
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json({
        ...namespace,
        settings: { ...namespace.settings, legacy: false },
      }),
    ),
    http.get("*/api/access-policies", () => jsonWithTotal(policies)),
    ...defaultHandlers,
  );
});

describe("friendly AI agents", () => {
  it("says what an agent can do and where it runs commands", async () => {
    agents = [claude, { ...claude, id: "other", name: "codex" }];
    policies = [
      mockAccessPolicy({
        action: "allow",
        subject: { type: "api-key", value: claude.id },
        filter: { all: true, tags: [] },
        logins: ["deploy"],
      }),
    ];
    renderAgents();

    const row = await screen.findByRole("row", { name: /claude-code/ });
    expect(row).toHaveTextContent("Sees devices and sessions");
    expect(await within(row).findByText(/any device as deploy/)).toBeVisible();
    expect(
      await within(screen.getByRole("row", { name: /codex/ })).findByText(
        "Runs no commands",
      ),
    ).toBeInTheDocument();
  });

  it("adds an agent that runs commands and hands over how to connect it", async () => {
    agents = [claude];
    let key: unknown;
    let policy: unknown;
    server.use(
      http.post("*/api/namespaces/api-key", async ({ request }) => {
        key = await request.json();
        return HttpResponse.json({ ...claude, id: "new", key: "s3cr3t" });
      }),
      http.post("*/api/access-policies", async ({ request }) => {
        policy = await request.json();
        return HttpResponse.json({}, { status: 201 });
      }),
    );
    const user = await openAdd();
    await waitFor(() =>
      expect(screen.getByLabelText("Name")).toHaveValue("claude-code-2"),
    );
    await user.click(
      await screen.findByRole("checkbox", { name: /Run commands/ }),
    );
    expect(screen.getByRole("button", { name: "Add agent" })).toBeDisabled();
    await user.type(screen.getByLabelText("As which users?"), "deploy{Enter}");

    expect(await screen.findByText(/s3cr3t/)).toHaveTextContent(
      "claude plugin install shellhub",
    );
    expect(key).toEqual({
      name: "claude-code-2",
      role: "observer",
      expires_at: 365,
      type: "mcp",
    });
    expect(policy).toMatchObject({
      subject: { type: "api-key", value: "new" },
      filter: { all: true },
      logins: ["deploy"],
      action: "allow",
    });
  });

  it("keeps the agent and says so when its policy cannot be created", async () => {
    server.use(
      http.post("*/api/namespaces/api-key", () =>
        HttpResponse.json({ ...claude, key: "s3cr3t" }),
      ),
      http.post("*/api/access-policies", () =>
        HttpResponse.json({}, { status: 500 }),
      ),
    );
    const user = await openAdd();
    await user.click(
      await screen.findByRole("checkbox", { name: /Run commands/ }),
    );
    await user.type(screen.getByLabelText("As which users?"), "deploy{Enter}");

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "cannot run commands yet",
    );
    expect(screen.getByText(/s3cr3t/)).toBeInTheDocument();
  });

  it("gives the address and the key to an agent without a recipe", async () => {
    server.use(
      http.post("*/api/namespaces/api-key", () =>
        HttpResponse.json({ ...claude, key: "s3cr3t" }),
      ),
    );
    const user = await openAdd();
    await user.click(screen.getByRole("button", { name: "Another one" }));
    expect(screen.getByLabelText("Name")).toHaveValue("ai-agent");
    await user.click(screen.getByRole("button", { name: "Add agent" }));

    expect(await screen.findByText("s3cr3t")).toBeInTheDocument();
    expect(screen.getByText(/\/mcp$/)).toBeInTheDocument();
  });

  it("changes whether an agent manages devices", async () => {
    agents = [claude];
    let body: unknown;
    server.use(
      http.patch("*/api/namespaces/api-key/:key", async ({ request }) => {
        body = await request.json();
        return new HttpResponse(null, { status: 200 });
      }),
    );
    const user = renderAgents();
    await user.click(
      await screen.findByRole("button", { name: "Edit claude-code" }),
    );
    await user.click(screen.getByRole("checkbox", { name: /Manage devices/ }));
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(body).toEqual({ role: "administrator" });
  });

  it("removes an agent after asking", async () => {
    agents = [claude];
    server.use(
      http.delete("*/api/namespaces/api-key/:key", () => {
        agents = [];
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = renderAgents();
    await user.click(
      await screen.findByRole("button", { name: "Remove claude-code" }),
    );
    await user.click(screen.getByRole("button", { name: "Remove" }));

    expect(await screen.findByText("No AI agents yet")).toBeInTheDocument();
  });
});

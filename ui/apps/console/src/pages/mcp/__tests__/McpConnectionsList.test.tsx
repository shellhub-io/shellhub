import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { ClipboardProvider } from "@/components/common/ClipboardProvider";
import {
  mockAccessPolicy,
  mockApiKey,
  mockNamespace,
  mockSshIdentity,
} from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { server, jsonWithTotal } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import McpConnectionsList from "../McpConnectionsList";

vi.mock("@/components/common/Modal", async () => ({
  default: (await import("@/tests/mocks")).MockModal,
}));

const connection = mockApiKey();

function serve(
  policies: ReturnType<typeof mockAccessPolicy>[],
  keys: ReturnType<typeof mockSshIdentity>[] = [],
  legacy = false,
) {
  const namespace = mockNamespace();
  server.use(
    http.get("*/info", () => HttpResponse.json({})),
    http.get("*/api/namespaces/api-key", () => jsonWithTotal([connection])),
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json({
        ...namespace,
        settings: { ...namespace.settings, legacy },
      }),
    ),
    http.get("*/api/access-policies", () => jsonWithTotal(policies)),
    http.get("*/api/namespaces/api-key/:name/ssh-identities", () =>
      HttpResponse.json(keys),
    ),
    ...defaultHandlers,
  );
}

function renderList() {
  render(
    <ClipboardProvider>
      <McpConnectionsList onRegister={vi.fn()} />
    </ClipboardProvider>,
    { wrapper: createTestWrapper({ initialEntries: ["/ai"] }) },
  );
}

async function openMenuItem(label: string) {
  const user = userEvent.setup();
  renderList();

  await user.click(
    await screen.findByRole("button", { name: "Actions for claude" }),
  );
  await user.click(await screen.findByText(label));
}

const openSetup = () => openMenuItem("Setup");

const connectionKey = mockSshIdentity({
  principal_type: "api-key",
  principal_id: connection.id,
  principal_name: connection.name,
  fingerprint: "SHA256:agentkey",
});

describe("McpConnectionsList", () => {
  beforeEach(() => {
    seedAuthStore();
  });

  it("tells Setup that a connection a policy lets run commands gets its own SSH key", async () => {
    serve([
      mockAccessPolicy({ subject: { type: "api-key", value: connection.id } }),
    ]);

    await openSetup();

    expect(
      await screen.findByText(/creates its own SSH key/i),
    ).toBeInTheDocument();
  });

  it("says nothing about SSH keys in Setup for a connection that only reads", async () => {
    serve([]);

    await openSetup();

    expect(await screen.findByText(/set up an ai client/i)).toBeInTheDocument();
    expect(
      screen.queryByText(/creates its own SSH key/i),
    ).not.toBeInTheDocument();
  });

  it("does not claim a connection runs no commands to a role that cannot see its policies or keys", async () => {
    seedAuthStore({ role: "observer" });
    serve(
      [
        mockAccessPolicy({
          subject: { type: "api-key", value: connection.id },
        }),
      ],
      [connectionKey],
    );

    renderList();

    expect(
      await screen.findByText(/runs commands: unknown/i),
    ).toBeInTheDocument();
  });

  it("says no connection runs commands in a legacy namespace", async () => {
    serve(
      [
        mockAccessPolicy({
          subject: { type: "api-key", value: connection.id },
        }),
      ],
      [connectionKey],
      true,
    );

    renderList();

    expect(await screen.findByText("Reads the fleet")).toBeInTheDocument();
    expect(screen.queryByText(/and runs commands/i)).not.toBeInTheDocument();
    expect(
      screen.queryByText(/runs commands: unknown/i),
    ).not.toBeInTheDocument();
  });

  it("does not claim a connection runs no commands when its keys could not be read", async () => {
    serve([], [connectionKey]);
    server.use(
      http.get("*/api/namespaces/api-key/:name/ssh-identities", () =>
        HttpResponse.json({}, { status: 500 }),
      ),
    );

    renderList();

    expect(
      await screen.findByText(/runs commands: unknown/i),
    ).toBeInTheDocument();
  });

  it("counts the SSH keys a connection holds beside where it runs commands", async () => {
    serve(
      [
        mockAccessPolicy({
          subject: { type: "api-key", value: connection.id },
        }),
      ],
      [connectionKey],
    );

    renderList();

    expect(await screen.findByText(/1 SSH key/)).toBeInTheDocument();
  });

  it("flags a connection holding a key that no policy lets run anywhere", async () => {
    serve([], [connectionKey]);

    renderList();

    expect(await screen.findByText(/nowhere yet/i)).toBeInTheDocument();
    expect(screen.getByText(/1 SSH key/)).toBeInTheDocument();
    expect(
      screen.getByText("Reads the fleet and runs commands"),
    ).toBeInTheDocument();
  });

  it("shows a connection's SSH keys from its row menu", async () => {
    serve(
      [
        mockAccessPolicy({
          subject: { type: "api-key", value: connection.id },
        }),
      ],
      [connectionKey],
    );

    await openMenuItem("SSH access");

    expect(await screen.findByText(/SHA256:agentkey/)).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /^add/i }),
    ).not.toBeInTheDocument();
  });

  it("points to the AI client for a key instead of offering to paste one", async () => {
    serve([], []);

    await openMenuItem("SSH access");

    expect(
      await screen.findByText(/the AI client asks for its own key/i),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /^add/i }),
    ).not.toBeInTheDocument();
  });

  it("disables SSH access for a role that does not manage SSH identities", async () => {
    seedAuthStore({ role: "operator" });
    serve([]);
    const user = userEvent.setup();

    renderList();
    await user.click(
      await screen.findByRole("button", { name: "Actions for claude" }),
    );

    expect(await screen.findByText("Setup")).toBeInTheDocument();
    const sshAccess = screen.getByRole("menuitem", { name: /ssh access/i });
    expect(
      screen
        .getAllByTitle(/don't have permission/i)
        .some((restricted) => restricted.contains(sshAccess)),
    ).toBe(true);
  });

  it("does not call policies a failure for a role that cannot list them", async () => {
    seedAuthStore({ role: "observer" });
    serve([]);
    server.use(
      http.get("*/api/access-policies", () =>
        HttpResponse.json({ message: "forbidden" }, { status: 403 }),
      ),
    );

    renderList();

    expect(await screen.findByText("claude")).toBeInTheDocument();
    expect(
      screen.queryByText(/access policies failed to load/i),
    ).not.toBeInTheDocument();
  });
});

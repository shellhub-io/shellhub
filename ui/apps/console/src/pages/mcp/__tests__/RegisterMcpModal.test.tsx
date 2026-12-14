import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import RegisterMcpDrawer from "../RegisterMcpDrawer";
import { server } from "@/tests/msw";
import { defaultHandlers } from "@/tests/handlers";
import { mockNamespace } from "@/tests/factories";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import { ClipboardProvider } from "@/components/common/ClipboardProvider";

vi.mock("@/components/common/Modal", async () => ({
  default: (await import("@/tests/mocks")).MockModal,
}));

const KEY_ID = "c629572a-b643-4301-90fe-4572b00d007e";
const CREDENTIAL = "2f6a1d8e-5b0c-4e77-9a3f-0c1d2e3f4a5b";

const PUBLIC_KEY =
  "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGZ0ZXN0a2V5Zm9ydGhlYWdlbnQ agent@laptop";

let keyBodies: Record<string, unknown>[];
let identityBodies: { name: string; body: Record<string, unknown> }[];
let policyBodies: Record<string, unknown>[];

function serveNamespace(legacy: boolean) {
  const namespace = mockNamespace();
  server.use(
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json({
        ...namespace,
        settings: { ...namespace.settings, legacy },
      }),
    ),
  );
}

function renderDrawer() {
  return render(
    <ClipboardProvider>
      <RegisterMcpDrawer open onClose={vi.fn()} />
    </ClipboardProvider>,
    { wrapper: createTestWrapper() },
  );
}

const runCommands = () =>
  screen.findByRole("checkbox", { name: /run commands on devices/i });

async function register(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: /register/i }));
  expect(await screen.findByText("Connection registered")).toBeInTheDocument();
}

describe("RegisterMcpDrawer", () => {
  beforeEach(() => {
    keyBodies = [];
    identityBodies = [];
    policyBodies = [];
    server.use(
      ...defaultHandlers,
      http.get("*/info", () => HttpResponse.json({})),
      http.post("*/api/namespaces/api-key", async ({ request }) => {
        keyBodies.push((await request.json()) as Record<string, unknown>);
        return HttpResponse.json({
          id: KEY_ID,
          key: CREDENTIAL,
          tenant_id: "tenant-456",
          role: "observer",
          type: "mcp",
          name: "claude",
          expires_in: 0,
          created_at: "2024-01-01T00:00:00Z",
          updated_at: "2024-01-01T00:00:00Z",
        });
      }),
      http.post(
        "*/api/namespaces/api-key/:name/ssh-identities",
        async ({ request, params }) => {
          identityBodies.push({
            name: String(params.name),
            body: (await request.json()) as Record<string, unknown>,
          });
          return HttpResponse.json({});
        },
      ),
      http.post("*/api/access-policies", async ({ request }) => {
        policyBodies.push((await request.json()) as Record<string, unknown>);
        return HttpResponse.json({}, { status: 201 });
      }),
    );
    serveNamespace(false);
    seedAuthStore({ tenant: "tenant-456" });
  });

  it("mints a read-only key and writes no policy when it may only read", async () => {
    const user = userEvent.setup();
    renderDrawer();

    await user.type(screen.getByLabelText("Name"), "claude");
    await register(user);

    expect(keyBodies).toEqual([
      expect.objectContaining({ role: "observer", type: "mcp" }),
    ]);
    expect(identityBodies).toEqual([]);
    expect(policyBodies).toEqual([]);
    expect(screen.queryByText("~/.ssh/config")).not.toBeInTheDocument();
  });

  it("names the rule a name breaks before sending it", async () => {
    const user = userEvent.setup();
    renderDrawer();

    await user.type(screen.getByLabelText("Name"), "a.b.c");

    expect(
      await screen.findByText(
        "Name can only contain letters, numbers, - and _.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /register/i })).toBeDisabled();
    expect(keyBodies).toEqual([]);
  });

  it("leaves a key that runs commands read-only and gives it the pasted SSH key and a policy naming it", async () => {
    const user = userEvent.setup();
    renderDrawer();

    await user.type(screen.getByLabelText("Name"), "claude");
    await user.click(await runCommands());
    await user.type(
      screen.getByLabelText("As these Unix logins"),
      "deploy, readonly",
    );
    await user.type(screen.getByLabelText("Public key"), PUBLIC_KEY);
    await register(user);

    expect(keyBodies).toEqual([expect.objectContaining({ role: "observer" })]);
    await waitFor(() =>
      expect(identityBodies).toEqual([
        {
          name: "claude",
          body: expect.objectContaining({ data: PUBLIC_KEY, expires_in: 365 }),
        },
      ]),
    );
    await waitFor(() =>
      expect(policyBodies).toEqual([
        expect.objectContaining({
          subject: { type: "api-key", value: KEY_ID },
          filter: { all: true },
          logins: ["deploy", "readonly"],
        }),
      ]),
    );
    expect(await screen.findByText("~/.ssh/claude")).toBeInTheDocument();
  });

  it("says which step failed when the SSH key cannot be enrolled", async () => {
    server.use(
      http.post("*/api/namespaces/api-key/:name/ssh-identities", () =>
        HttpResponse.json({}, { status: 409 }),
      ),
    );
    const user = userEvent.setup();
    renderDrawer();

    await user.type(screen.getByLabelText("Name"), "claude");
    await user.click(await runCommands());
    await user.type(screen.getByLabelText("As these Unix logins"), "deploy");
    await user.type(screen.getByLabelText("Public key"), PUBLIC_KEY);
    await register(user);

    expect(
      await screen.findByText(/its SSH key could not be enrolled/i),
    ).toBeInTheDocument();
    expect(policyBodies).toEqual([]);
  });

  it("says which step failed when the access policy cannot be created", async () => {
    server.use(
      http.post("*/api/access-policies", () =>
        HttpResponse.json({}, { status: 500 }),
      ),
    );
    const user = userEvent.setup();
    renderDrawer();

    await user.type(screen.getByLabelText("Name"), "claude");
    await user.click(await runCommands());
    await user.type(screen.getByLabelText("As these Unix logins"), "deploy");
    await user.type(screen.getByLabelText("Public key"), PUBLIC_KEY);
    await register(user);

    expect(
      await screen.findByText(/its access policy could not be created/i),
    ).toBeInTheDocument();
  });

  it("refuses to register a key that runs commands as no login", async () => {
    const user = userEvent.setup();
    renderDrawer();

    await user.type(screen.getByLabelText("Name"), "claude");
    await user.click(await runCommands());
    await user.type(screen.getByLabelText("Public key"), PUBLIC_KEY);

    await waitFor(() =>
      expect(screen.getByRole("button", { name: /register/i })).toBeDisabled(),
    );
  });

  it("refuses to register a key that runs commands with something that is not a public key", async () => {
    const user = userEvent.setup();
    renderDrawer();

    await user.type(screen.getByLabelText("Name"), "claude");
    await user.click(await runCommands());
    await user.type(screen.getByLabelText("As these Unix logins"), "deploy");
    await user.type(screen.getByLabelText("Public key"), "my password");

    expect(
      await screen.findByText(/paste an OpenSSH public key/i),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /register/i })).toBeDisabled();
  });

  it("refuses to register a tagged reach with no tag", async () => {
    const user = userEvent.setup();
    renderDrawer();

    await user.type(screen.getByLabelText("Name"), "claude");
    await user.click(await runCommands());
    await user.type(screen.getByLabelText("As these Unix logins"), "deploy");
    await user.click(screen.getByRole("radio", { name: /devices tagged/i }));

    await waitFor(() =>
      expect(screen.getByRole("button", { name: /register/i })).toBeDisabled(),
    );
  });

  it("gives a key that manages the fleet the administrator role", async () => {
    const user = userEvent.setup();
    renderDrawer();

    await user.type(screen.getByLabelText("Name"), "claude");
    await user.click(
      screen.getByRole("checkbox", { name: /manage the fleet/i }),
    );
    await register(user);

    expect(keyBodies).toEqual([
      expect.objectContaining({ role: "administrator" }),
    ]);
  });

  it("does not offer running commands in a legacy namespace, where none could ever run", async () => {
    serveNamespace(true);
    const user = userEvent.setup();
    renderDrawer();

    await user.type(screen.getByLabelText("Name"), "claude");
    await register(user);

    expect(
      screen.queryByRole("checkbox", { name: /run commands on devices/i }),
    ).not.toBeInTheDocument();
    expect(keyBodies).toEqual([
      expect.objectContaining({ role: "observer", type: "mcp" }),
    ]);
    expect(policyBodies).toEqual([]);
  });

  it("does not offer running commands before it knows the namespace's mode", () => {
    server.use(
      http.get("*/api/namespaces/:tenant", async () => {
        await delay("infinite");
        return HttpResponse.json(mockNamespace());
      }),
    );
    renderDrawer();

    expect(
      screen.queryByRole("checkbox", { name: /run commands on devices/i }),
    ).not.toBeInTheDocument();
  });
});

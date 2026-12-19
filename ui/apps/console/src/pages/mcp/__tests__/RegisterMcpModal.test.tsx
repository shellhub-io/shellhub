import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { server } from "@/tests/msw";
import { defaultHandlers } from "@/tests/handlers";
import { mockApiKey, mockNamespace } from "@/tests/factories";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestQueryClient, createTestWrapper } from "@/tests/wrapper";
import { getNamespaceQueryKey } from "@/client";
import { ClipboardProvider } from "@/components/common/ClipboardProvider";
import RegisterMcpModal from "../RegisterMcpModal";

vi.mock("@/components/common/Modal", async () => ({
  default: (await import("@/tests/mocks")).MockModal,
}));

const KEY_ID = "c629572a-b643-4301-90fe-4572b00d007e";
const CREDENTIAL = "2f6a1d8e-5b0c-4e77-9a3f-0c1d2e3f4a5b";

let keyBodies: Record<string, unknown>[];
let policyBodies: Record<string, unknown>[];

function namespaceWith(legacy: boolean) {
  const namespace = mockNamespace();
  return { ...namespace, settings: { ...namespace.settings, legacy } };
}

function serveNamespace(legacy: boolean) {
  server.use(
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(namespaceWith(legacy)),
    ),
  );
}

function renderModal(loaded?: { legacy: boolean }) {
  const queryClient = createTestQueryClient();
  if (loaded) {
    queryClient.setQueryData(
      getNamespaceQueryKey({ path: { tenant: "tenant-456" } }),
      namespaceWith(loaded.legacy),
    );
  }
  render(
    <ClipboardProvider>
      <RegisterMcpModal open onClose={vi.fn()} />
    </ClipboardProvider>,
    { wrapper: createTestWrapper({ queryClient }) },
  );
}

const runCommands = () =>
  screen.findByRole("checkbox", { name: /run commands on devices/i });

async function register(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: /register/i }));
  expect(await screen.findByText("Connection registered")).toBeInTheDocument();
}

describe("RegisterMcpModal", () => {
  beforeEach(() => {
    keyBodies = [];
    policyBodies = [];
    server.use(
      ...defaultHandlers,
      http.get("*/info", () => HttpResponse.json({})),
      http.post("*/api/namespaces/api-key", async ({ request }) => {
        keyBodies.push((await request.json()) as Record<string, unknown>);
        return HttpResponse.json({
          ...mockApiKey({ id: KEY_ID, tenant_id: "tenant-456" }),
          key: CREDENTIAL,
        });
      }),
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
    renderModal();

    await user.type(screen.getByLabelText("Name"), "claude");
    await register(user);

    expect(keyBodies).toEqual([
      expect.objectContaining({ role: "observer", type: "mcp" }),
    ]);
    expect(policyBodies).toEqual([]);
  });

  it("names the rule a name breaks before sending it", async () => {
    const user = userEvent.setup();
    renderModal();

    await user.type(screen.getByLabelText("Name"), "a.b.c");

    expect(
      await screen.findByText(
        "Name can only contain letters, numbers, - and _.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /register/i })).toBeDisabled();
    expect(keyBodies).toEqual([]);
  });

  it("leaves a key that runs commands read-only, writes the policy naming it, and asks for no SSH key", async () => {
    const user = userEvent.setup();
    renderModal();

    await user.type(screen.getByLabelText("Name"), "claude");
    await user.click(await runCommands());
    await user.type(
      screen.getByLabelText("As these Unix logins"),
      "deploy, readonly",
    );
    expect(screen.queryByLabelText("Public key")).not.toBeInTheDocument();
    await register(user);

    expect(keyBodies).toEqual([expect.objectContaining({ role: "observer" })]);
    await waitFor(() =>
      expect(policyBodies).toEqual([
        expect.objectContaining({
          subject: { type: "api-key", value: KEY_ID },
          filter: { all: true },
          logins: ["deploy", "readonly"],
        }),
      ]),
    );
    expect(
      await screen.findByText(/creates its own SSH key/i),
    ).toBeInTheDocument();
  });

  it("says which step failed when the access policy cannot be created", async () => {
    server.use(
      http.post("*/api/access-policies", () =>
        HttpResponse.json({}, { status: 500 }),
      ),
    );
    const user = userEvent.setup();
    renderModal();

    await user.type(screen.getByLabelText("Name"), "claude");
    await user.click(await runCommands());
    await user.type(screen.getByLabelText("As these Unix logins"), "deploy");
    await register(user);

    expect(
      await screen.findByText(/its access policy could not be created/i),
    ).toBeInTheDocument();
  });

  it("refuses to register a key that runs commands as no login", async () => {
    const user = userEvent.setup();
    renderModal();

    await user.type(screen.getByLabelText("Name"), "claude");
    await user.click(await runCommands());

    await waitFor(() =>
      expect(screen.getByRole("button", { name: /register/i })).toBeDisabled(),
    );
  });

  it("refuses to register a tagged reach with no tag", async () => {
    const user = userEvent.setup();
    renderModal();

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
    renderModal();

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
    renderModal({ legacy: true });

    expect(
      screen.queryByRole("checkbox", { name: /run commands on devices/i }),
    ).not.toBeInTheDocument();

    await user.type(screen.getByLabelText("Name"), "claude");
    await register(user);

    expect(keyBodies).toEqual([
      expect.objectContaining({ role: "observer", type: "mcp" }),
    ]);
    expect(policyBodies).toEqual([]);
  });

  it("does not offer running commands to a role that cannot write the access policy", async () => {
    seedAuthStore({ tenant: "tenant-456", role: "operator" });
    const user = userEvent.setup();
    renderModal({ legacy: false });

    expect(
      screen.queryByRole("checkbox", { name: /run commands on devices/i }),
    ).not.toBeInTheDocument();

    await user.type(screen.getByLabelText("Name"), "claude");
    await register(user);

    expect(policyBodies).toEqual([]);
  });

  it("says the role is short when the server refuses the key", async () => {
    server.use(
      http.post("*/api/namespaces/api-key", () =>
        HttpResponse.json({}, { status: 403 }),
      ),
    );
    const user = userEvent.setup();
    renderModal();

    await user.type(screen.getByLabelText("Name"), "claude");
    await user.click(
      screen.getByRole("checkbox", { name: /manage the fleet/i }),
    );
    await user.click(screen.getByRole("button", { name: /register/i }));

    expect(
      await screen.findByText(
        /your role cannot register a connection that does this/i,
      ),
    ).toBeInTheDocument();
  });

  it("does not offer running commands before it knows the namespace's mode", () => {
    server.use(
      http.get("*/api/namespaces/:tenant", async () => {
        await delay("infinite");
        return HttpResponse.json(mockNamespace());
      }),
    );
    renderModal();

    expect(
      screen.queryByRole("checkbox", { name: /run commands on devices/i }),
    ).not.toBeInTheDocument();
  });
});

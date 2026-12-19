import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { provisioningKeyGetOptions, type ProvisioningKey } from "@/client";
import { mockProvisioningKey } from "@/tests/factories";
import { server, jsonWithTotal } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestQueryClient, createTestWrapper } from "@/tests/wrapper";
import EditProvisioningKeyModal from "../EditProvisioningKeyModal";

vi.mock("@/components/common/Modal", async () => ({
  default: (await import("@/tests/mocks")).MockModal,
}));

function captureUpdateBody() {
  const captured: { body?: Record<string, unknown> } = {};
  server.use(
    http.patch(
      "*/api/namespaces/provisioning-key/:key",
      async ({ request }) => {
        captured.body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({});
      },
    ),
  );
  return captured;
}

function storeKey(fields: () => Parameters<typeof mockProvisioningKey>[0]) {
  server.use(
    http.get("*/api/namespaces/provisioning-key/:key", ({ params }) =>
      HttpResponse.json(
        mockProvisioningKey({ ...fields(), name: String(params.key) }),
      ),
    ),
  );
}

function renderModal(
  provisioningKey: ProvisioningKey,
  queryClient = createTestQueryClient(),
) {
  const onClose = vi.fn();
  const user = userEvent.setup();
  const view = render(
    <EditProvisioningKeyModal
      provisioningKey={provisioningKey}
      onClose={onClose}
    />,
    { wrapper: createTestWrapper({ queryClient }) },
  );
  const reopen = () => {
    view.rerender(
      <EditProvisioningKeyModal provisioningKey={null} onClose={onClose} />,
    );
    view.rerender(
      <EditProvisioningKeyModal
        provisioningKey={provisioningKey}
        onClose={onClose}
      />,
    );
  };
  return { onClose, user, reopen };
}

function allowlistKey() {
  return mockProvisioningKey({ name: "fleet", mode: "allowlist" });
}

async function waitForSaveEnabled() {
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "Save" })).toBeEnabled(),
  );
}

async function saveOnceEnabled(user: UserEvent, onClose: () => void) {
  await waitForSaveEnabled();
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(onClose).toHaveBeenCalled());
}

describe("EditProvisioningKeyModal", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    seedAuthStore({ tenant: "00000000-0000-4000-0000-000000000000" });
    server.use(http.get("*/api/tags", () => jsonWithTotal([])));
    storeKey(() => ({}));
  });

  it("saves the renamed key and keeps the stored webhook secret", async () => {
    const captured = captureUpdateBody();
    const { onClose, user } = renderModal(
      mockProvisioningKey({
        name: "fleet",
        mode: "webhook",
        webhook_url: "https://hooks.example.com/provision",
      }),
    );

    const name = screen.getByLabelText("Name");
    expect(name).toHaveValue("fleet");
    await user.clear(name);
    await user.type(name, "fleet-renamed");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(captured.body).toMatchObject({
      name: "fleet-renamed",
      mode: "webhook",
      webhook_url: "https://hooks.example.com/provision",
    });
    expect(captured.body).not.toHaveProperty("webhook_secret");
  });

  it("fills the allowed identities from the key's own route and saves them back", async () => {
    storeKey(() => ({
      mode: "allowlist",
      allowed_identities: ["aa:bb:cc:dd:ee:ff", "sn-99f2"],
    }));
    const captured = captureUpdateBody();
    const { onClose, user } = renderModal(allowlistKey());

    expect(
      screen.getByText("Loading this key's allowed identities…"),
    ).toBeInTheDocument();
    expect(screen.getByLabelText("Allowed identities")).toBeDisabled();
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
    await saveOnceEnabled(user, onClose);
    expect(screen.getByLabelText("Allowed identities")).toBeEnabled();

    expect(captured.body).toMatchObject({
      mode: "allowlist",
      allowed_identities: ["aa:bb:cc:dd:ee:ff", "sn-99f2"],
    });
  });

  it("keeps the identities it filled when the key is read again while open", async () => {
    let stored = ["sn-1"];
    storeKey(() => ({ mode: "allowlist", allowed_identities: stored }));
    const captured = captureUpdateBody();
    const queryClient = createTestQueryClient();
    const { onClose, user } = renderModal(allowlistKey(), queryClient);

    await waitForSaveEnabled();

    stored = ["sn-from-another-admin"];
    await act(() => queryClient.refetchQueries());

    await saveOnceEnabled(user, onClose);
    expect(captured.body).toMatchObject({ allowed_identities: ["sn-1"] });
  });

  it("fills the identities again when the modal is opened a second time", async () => {
    storeKey(() => ({
      mode: "allowlist",
      allowed_identities: ["sn-1", "sn-2"],
    }));
    const captured = captureUpdateBody();
    const { onClose, user, reopen } = renderModal(allowlistKey());

    await waitForSaveEnabled();
    reopen();
    await saveOnceEnabled(user, onClose);

    expect(captured.body).toMatchObject({
      allowed_identities: ["sn-1", "sn-2"],
    });
  });

  it("saves the identities the server holds, not a list cached before it changed", async () => {
    storeKey(() => ({
      mode: "allowlist",
      allowed_identities: ["sn-1", "sn-3"],
    }));
    const queryClient = createTestQueryClient();
    queryClient.setQueryData(
      provisioningKeyGetOptions({ path: { key: "fleet" } }).queryKey,
      mockProvisioningKey({
        name: "fleet",
        mode: "allowlist",
        allowed_identities: ["sn-1"],
      }),
    );
    const captured = captureUpdateBody();
    const { onClose, user } = renderModal(allowlistKey(), queryClient);

    await saveOnceEnabled(user, onClose);

    expect(captured.body).toMatchObject({
      allowed_identities: ["sn-1", "sn-3"],
    });
  });

  it("offers the identities a key kept from an earlier allowlist mode", async () => {
    storeKey(() => ({ mode: "manual", allowed_identities: ["sn-99f2"] }));
    const captured = captureUpdateBody();
    const { onClose, user } = renderModal(
      mockProvisioningKey({ name: "fleet", mode: "manual" }),
    );

    await user.click(screen.getByRole("radio", { name: /allowlist/i }));
    await saveOnceEnabled(user, onClose);

    expect(captured.body).toMatchObject({
      mode: "allowlist",
      allowed_identities: ["sn-99f2"],
    });
  });

  it("does not save an allowlist key whose identities could not be read", async () => {
    server.use(
      http.get("*/api/namespaces/provisioning-key/:key", () =>
        HttpResponse.json({ message: "boom" }, { status: 500 }),
      ),
    );
    renderModal(allowlistKey());

    expect(
      await screen.findByText(/Couldn't load this key's allowed identities/),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
  });

  it("blocks a usage limit lowered below the devices already registered", async () => {
    const { user } = renderModal(
      mockProvisioningKey({ usage_limit: 3, used_times: 3 }),
    );
    const save = screen.getByRole("button", { name: "Save" });
    expect(save).toBeEnabled();

    await user.click(screen.getByRole("button", { name: "Decrease" }));

    expect(
      screen.getByText(
        "Limit can't be below the 3 devices already registered with this key.",
      ),
    ).toBeInTheDocument();
    expect(save).toBeDisabled();
  });
});

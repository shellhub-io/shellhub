import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server, jsonWithTotal } from "@/tests/msw";
import { mockProvisioningKey } from "@/tests/factories";
import { createTestWrapper } from "@/tests/wrapper";
import { seedAuthStore } from "@/tests/seedAuthStore";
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

describe("EditProvisioningKeyModal", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    seedAuthStore({ tenant: "00000000-0000-4000-0000-000000000000" });
    server.use(http.get("*/api/tags", () => jsonWithTotal([])));
  });

  it("saves the renamed key and keeps the stored webhook secret", async () => {
    const captured = captureUpdateBody();
    const onClose = vi.fn();
    const user = userEvent.setup();
    render(
      <EditProvisioningKeyModal
        provisioningKey={mockProvisioningKey({
          name: "fleet",
          mode: "webhook",
          webhook_url: "https://hooks.example.com/provision",
        })}
        onClose={onClose}
      />,
      { wrapper: createTestWrapper() },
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

  it("blocks a usage limit lowered below the devices already registered", async () => {
    const user = userEvent.setup();
    render(
      <EditProvisioningKeyModal
        provisioningKey={mockProvisioningKey({ usage_limit: 3, used_times: 3 })}
        onClose={vi.fn()}
      />,
      { wrapper: createTestWrapper() },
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

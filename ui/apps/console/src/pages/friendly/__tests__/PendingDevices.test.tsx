import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import type { Device } from "@/client";
import { useInterfaceStore } from "@/stores/interfaceStore";
import {
  mockDevice,
  mockNamespace,
  mockProvisioningKey,
} from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import PendingDevices from "../PendingDevices";

let devices: Device[] = [];

function renderPage() {
  render(<PendingDevices />, {
    wrapper: createTestWrapper({ initialEntries: ["/devices/pending"] }),
  });
  return userEvent.setup();
}

beforeEach(() => {
  devices = [
    mockDevice({
      uid: "new",
      name: "greenhouse",
      status: "pending",
      provisioning_key_id: "digest",
      position: { latitude: 41.88, longitude: -87.63 },
    }),
  ];
  seedAuthStore();
  useInterfaceStore.getState().setInterface("friendly");
  server.use(
    http.get("*/api/namespaces/provisioning-key", () =>
      jsonWithTotal([mockProvisioningKey({ id: "digest", name: "field-kit" })]),
    ),
    ...defaultHandlers,
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(mockNamespace()),
    ),
    http.get("*/api/devices", ({ request }) => {
      const status = new URL(request.url).searchParams.get("status");
      return jsonWithTotal(devices.filter((d) => d.status === status));
    }),
    http.patch("*/api/devices/:uid/:status", ({ params }) => {
      devices = devices.map((device) =>
        device.uid === params.uid
          ? {
              ...device,
              status: params.status === "accept" ? "accepted" : "rejected",
            }
          : device,
      );
      return new HttpResponse(null, { status: 200 });
    }),
  );
});

afterEach(() => {
  useInterfaceStore.getState().setInterface("classic");
});

describe("friendly PendingDevices", () => {
  it("says where a waiting device is asking from and with which key", async () => {
    renderPage();

    expect(
      await screen.findByRole("heading", {
        name: "A device is waiting for your approval",
      }),
    ).toBeInTheDocument();
    expect(screen.getByText(/near Chicago/)).toBeInTheDocument();
    expect(
      await screen.findByRole("link", { name: "field-kit" }),
    ).toHaveAttribute("href", expect.stringContaining("digest"));
  });

  it("moves a rejected device out of the queue, ready to accept after all", async () => {
    const user = renderPage();

    await user.click(
      await screen.findByRole("button", { name: "Reject greenhouse" }),
    );
    await user.click(await screen.findByRole("button", { name: "Reject" }));

    expect(
      await screen.findByText("No device is waiting."),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("button", { name: "Accept greenhouse" }),
    ).toBeInTheDocument();
  });

  it("puts the ones waiting longest first when asked to", async () => {
    const orders: (string | null)[] = [];
    server.use(
      http.get("*/api/devices", ({ request }) => {
        const query = new URL(request.url).searchParams;
        if (query.get("status") === "pending")
          orders.push(query.get("order_by"));
        return jsonWithTotal(devices, 2);
      }),
    );
    const user = renderPage();

    await user.click(
      await screen.findByRole("button", { name: /^Sort waiting devices/ }),
    );
    await user.click(screen.getByRole("menuitem", { name: "Oldest first" }));

    await waitFor(() => expect(orders.at(-1)).toBe("asc"));
  });

  it("accepts the ones picked and says why one was left waiting", async () => {
    devices = Array.from({ length: 11 }, (_, index) =>
      mockDevice({
        uid: `uid-${index}`,
        name: `meter-${index}`,
        status: "pending",
      }),
    );
    devices[2].provisioning_key_id = "digest";
    server.use(
      http.patch("*/api/devices/uid-2/accept", () =>
        HttpResponse.json(
          { message: "provisioning key usage limit reached" },
          { status: 403 },
        ),
      ),
      http.patch("*/api/devices/uid-1/accept", () =>
        HttpResponse.json(
          {
            message:
              "accepting the device replaces an offline device with the same identity and deletes its record",
            fields: { replace: "old-meter" },
          },
          { status: 409 },
        ),
      ),
    );
    const user = renderPage();

    await user.click(
      await screen.findByRole("checkbox", { name: "Select meter-0" }),
    );
    await user.click(screen.getByRole("checkbox", { name: "Select meter-1" }));
    await user.click(screen.getByRole("checkbox", { name: "Select meter-2" }));
    await user.click(screen.getByRole("button", { name: "Accept 3 selected" }));
    await user.click(screen.getByRole("button", { name: "Accept" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      /It would take the place of old-meter.*meter-1/,
    );
    expect(
      screen.getByRole("link", { name: "Raise the limit of field-kit" }),
    ).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.queryByText("meter-0")).not.toBeInTheDocument(),
    );
  });
});

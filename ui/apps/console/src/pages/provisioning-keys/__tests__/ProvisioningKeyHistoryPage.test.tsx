import { describe, it, expect, beforeEach } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Route, Routes } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { server, jsonWithTotal } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import {
  mockLegacyNamespace,
  mockNamespace,
  mockProvisioningKey,
  mockProvisioningKeyEvent,
} from "@/tests/factories";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { fullText } from "@/tests/fullText";
import ProvisioningKeyHistoryPage from "../ProvisioningKeyHistoryPage";

const TENANT = "tenant-1";
let reveals = 0;

function renderPage(
  key = mockProvisioningKey({
    id: "fleet-digest",
    name: "fleet-key",
    key_hint: "7e015c8d",
    usage_limit: 10,
    used_times: 3,
  }),
) {
  server.use(
    http.get("*/api/namespaces/provisioning-key", () => jsonWithTotal([key])),
    http.get("*/api/namespaces/provisioning-key/:key/reveal", () => {
      reveals += 1;
      return HttpResponse.json({ key: "the-secret" });
    }),
  );
  return render(
    <Routes>
      <Route
        path="/devices/add/fleet/:id/activity"
        element={<ProvisioningKeyHistoryPage />}
      />
    </Routes>,
    {
      wrapper: createTestWrapper({
        initialEntries: [`/devices/add/fleet/${key.id}/activity`],
      }),
    },
  );
}

beforeEach(() => {
  reveals = 0;
  seedAuthStore({ tenant: TENANT });
  server.use(
    http.get(`*/api/namespaces/${TENANT}`, () =>
      HttpResponse.json(mockNamespace({ tenant_id: TENANT })),
    ),
    http.get("*/api/namespaces/provisioning-key/:id/history", () =>
      jsonWithTotal([
        mockProvisioningKeyEvent({
          id: "waiting",
          device_uid: "device-2",
          hostname: "kiosk-02",
          device_status: "pending",
          timestamp: "2024-03-05T10:00:00Z",
        }),
        mockProvisioningKeyEvent({
          id: "accepted",
          hostname: "edge-01",
          decided_status: "accepted",
          timestamp: "2024-03-04T09:00:00Z",
        }),
      ]),
    ),
  );
});

describe("Provisioning key page", () => {
  it("counts the key's uses against its allowance", async () => {
    renderPage();

    expect(
      await screen.findByText(fullText("3 of 10 devices")),
    ).toBeInTheDocument();
  });

  it("offers a decision on a device still waiting", async () => {
    renderPage();

    expect(await screen.findByText("Waiting for you")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Accept" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Reject" })).toBeInTheDocument();
  });

  it("offers a decision again on a rejected device sent back to pending", async () => {
    server.use(
      http.get("*/api/namespaces/provisioning-key/:id/history", () =>
        jsonWithTotal([
          mockProvisioningKeyEvent({
            hostname: "kiosk-03",
            decided_status: "rejected",
            device_status: "pending",
          }),
        ]),
      ),
    );
    renderPage();

    expect(await screen.findByText("Waiting for you")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Reject" })).toBeInTheDocument();
    expect(screen.queryByText(/Accept instead/)).not.toBeInTheDocument();
  });

  it("records a replacement as an entry of its own, naming the device it replaced", async () => {
    server.use(
      http.get("*/api/namespaces/provisioning-key/:id/history", () =>
        jsonWithTotal([
          mockProvisioningKeyEvent({
            id: "replacement",
            device_uid: "device-new",
            hostname: "fresh-image",
            is_current: false,
            replaced: {
              uid: "device-old",
              name: "field-box",
              at: "2024-03-05T10:00:00Z",
            },
            timestamp: "2024-03-05T10:00:00Z",
          }),
          mockProvisioningKeyEvent({
            id: "enrollment",
            device_uid: "device-new",
            hostname: "fresh-image",
            decided_status: "accepted",
            device_status: "accepted",
            is_current: true,
            timestamp: "2024-03-05T09:59:00Z",
          }),
        ]),
      ),
    );
    renderPage();

    expect(await screen.findByText("· replaced a device")).toBeInTheDocument();
    expect(
      screen.getByText(
        fullText(
          "Took the place of field-box, which was offline and reported the same identity. Its record was deleted.",
        ),
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("· accepted")).toBeInTheDocument();
    expect(screen.getByText("2 of 2 entries")).toBeInTheDocument();
  });

  it("narrows the key's registrations to the hostnames containing the search", async () => {
    let searched: string | null = null;
    server.use(
      http.get(
        "*/api/namespaces/provisioning-key/:id/history",
        ({ request }) => {
          searched = new URL(request.url).searchParams.get(
            "filters[hostname][contains]",
          );
          return jsonWithTotal(
            searched === "kiosk"
              ? [
                  mockProvisioningKeyEvent({
                    id: "waiting",
                    hostname: "kiosk-02",
                  }),
                ]
              : [],
          );
        },
      ),
    );
    const user = userEvent.setup();
    renderPage();

    await user.type(
      await screen.findByRole("searchbox", {
        name: "Search registrations by hostname",
      }),
      "kiosk",
    );

    expect(
      await screen.findByRole("link", { name: "kiosk-02" }),
    ).toBeInTheDocument();
    expect(searched).toBe("kiosk");
  });

  it("groups registrations by the day they happened", async () => {
    renderPage();

    expect(await screen.findByText("Mar 5, 2024")).toBeInTheDocument();
    expect(screen.getByText("Mar 4, 2024")).toBeInTheDocument();
  });

  it("fetches the key's secret only when asked to show it", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.click(await screen.findByRole("button", { name: /Details/ }));
    expect(screen.getByText(/7e015c8d•+/)).toBeInTheDocument();
    expect(reveals).toBe(0);

    await user.click(screen.getByRole("button", { name: "Show" }));

    expect(await screen.findByText("the-secret")).toBeInTheDocument();
    expect(reveals).toBe(1);
  });

  it("opens the details of a webhook key without being asked", async () => {
    renderPage(
      mockProvisioningKey({
        id: "hook-digest",
        name: "hook-key",
        mode: "webhook",
        webhook_url: "https://hooks.example.com/v1/enroll/devices",
      }),
    );

    expect(
      await screen.findByText("https://hooks.example.com/v1/enroll/devices"),
    ).toBeInTheDocument();
  });

  it("reads an allowlist key's identities from the key's own route", async () => {
    const key = mockProvisioningKey({
      id: "allow-digest",
      name: "allow-key",
      mode: "allowlist",
    });
    server.use(
      http.get("*/api/namespaces/provisioning-key/:key", () =>
        HttpResponse.json({
          ...key,
          allowed_identities: ["aa:bb:cc:dd:ee:ff", "sn-99f2"],
        }),
      ),
    );
    const user = userEvent.setup();
    renderPage(key);

    expect(await screen.findByText(/2 identities/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /Details/ }));
    expect(screen.getByText("sn-99f2")).toBeInTheDocument();
  });

  it("says an allowlist key's identities failed to load instead of listing none", async () => {
    const key = mockProvisioningKey({
      id: "allow-digest",
      name: "allow-key",
      mode: "allowlist",
    });
    server.use(
      http.get("*/api/namespaces/provisioning-key/:key", () =>
        HttpResponse.json({ message: "boom" }, { status: 500 }),
      ),
    );
    const user = userEvent.setup();
    renderPage(key);

    await user.click(await screen.findByRole("button", { name: /Details/ }));
    expect(
      await screen.findByText("Couldn't load this key's allowed identities."),
    ).toBeInTheDocument();
  });

  it("is the pending queue of a legacy namespace, with nothing to edit or disable", async () => {
    server.use(
      http.get(`*/api/namespaces/${TENANT}`, () =>
        HttpResponse.json(mockLegacyNamespace({ tenant_id: TENANT })),
      ),
    );
    renderPage(
      mockProvisioningKey({
        id: "legacy-digest",
        name: "legacy",
        type: "legacy",
      }),
    );

    expect(
      await screen.findByRole("heading", { name: "Pending devices" }),
    ).toBeInTheDocument();
    expect(screen.queryByText("Deprecated")).not.toBeInTheDocument();
    expect(screen.queryByText("Fleet")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Provisioning key actions" }),
    ).not.toBeInTheDocument();
    expect(await screen.findByText("Waiting for you")).toBeInTheDocument();
  });
});

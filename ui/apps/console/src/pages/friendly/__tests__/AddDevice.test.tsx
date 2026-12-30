import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Device } from "@/client";
import { useTerminalStore } from "@/stores/terminalStore";
import {
  mockDevice,
  mockLegacyNamespace,
  mockNamespace,
  mockPairingAccepted,
} from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import AddDevice from "../AddDevice";

const OLD = mockDevice({ uid: "old", name: "old-one" });
const NEW = { created_at: "2024-03-01T00:00:00Z" };

let accepted: Device[] = [];
let pending: Device[] = [];

function serveNamespace(legacy: boolean) {
  server.use(
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(legacy ? mockLegacyNamespace() : mockNamespace()),
    ),
  );
}

function renderPage() {
  return render(
    <Routes>
      <Route path="/devices/add" element={<AddDevice />} />
    </Routes>,
    { wrapper: createTestWrapper({ initialEntries: ["/devices/add"] }) },
  );
}

async function afterFirstRead() {
  await waitFor(() => expect(reads).toBeGreaterThanOrEqual(2));
}

let reads = 0;

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  reads = 0;
  accepted = [OLD];
  pending = [];
  useTerminalStore.setState({ sessions: [], reconnectTarget: null });
  seedAuthStore();
  server.use(
    ...defaultHandlers,
    http.get("*/api/devices", ({ request }) => {
      reads += 1;
      return jsonWithTotal(
        new URL(request.url).searchParams.get("status") === "pending"
          ? pending
          : accepted,
      );
    }),
  );
  serveNamespace(false);
});

afterEach(() => {
  vi.useRealTimers();
});

describe("friendly AddDevice", () => {
  it("announces a device that joins while the page waits, and connects to it", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    renderPage();
    expect(
      await screen.findByText("Waiting for your device…"),
    ).toBeInTheDocument();
    await afterFirstRead();

    accepted = [mockDevice({ uid: "new", name: "greenhouse", ...NEW }), OLD];
    await vi.advanceTimersByTimeAsync(3500);

    await user.click(
      await screen.findByRole("button", { name: "Connect to greenhouse" }),
    );
    expect(useTerminalStore.getState().reconnectTarget).toMatchObject({
      deviceUid: "new",
    });
    expect(screen.queryByText("old-one")).not.toBeInTheDocument();
  });

  it("does not take an older device for a newcomer once a newer one is removed", async () => {
    accepted = [mockDevice({ uid: "newest", name: "newest", ...NEW })];
    renderPage();
    await afterFirstRead();

    accepted = [OLD];
    const before = reads;
    await vi.advanceTimersByTimeAsync(3500);
    await waitFor(() => expect(reads).toBeGreaterThan(before));

    expect(screen.getByText("Waiting for your device…")).toBeInTheDocument();
  });

  it("sends a device that needs approval to its review", async () => {
    renderPage();
    await afterFirstRead();

    pending = [
      mockDevice({ uid: "p", name: "stranger", status: "pending", ...NEW }),
    ];
    await vi.advanceTimersByTimeAsync(3500);

    expect(await screen.findByRole("link", { name: "Review" })).toHaveAttribute(
      "href",
      "/devices/p",
    );
  });

  it("asks for the code in a new namespace and sends no credential", async () => {
    renderPage();
    expect(
      await screen.findByLabelText("Code from the device"),
    ).toBeInTheDocument();
    expect(screen.getByText(/install\.sh/)).not.toHaveTextContent("TENANT_ID");
  });

  it("takes the next code after a device is accepted", async () => {
    let paired: unknown = null;
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    server.use(
      http.get("*/api/namespaces", () => jsonWithTotal([mockNamespace()])),
      http.get("*/api/devices/login-code/:code", () =>
        HttpResponse.json({ kind: "pairing", name: "greenhouse" }),
      ),
      http.post("*/api/devices/pairing/:code/accept", async ({ request }) => {
        paired = await request.json();
        return HttpResponse.json(mockPairingAccepted());
      }),
      http.get("*/api/devices/:uid", () =>
        HttpResponse.json(mockDevice({ uid: "new-uid" })),
      ),
    );
    renderPage();

    await user.type(
      await screen.findByLabelText("Code from the device"),
      "http://shellhub.test/accept-device?code=99P7ASC7{Enter}",
    );
    await user.click(await screen.findByRole("button", { name: "Accept" }));

    expect(await screen.findByLabelText("Code from the device")).toHaveValue(
      "",
    );
    expect(paired).toEqual({ tenant_id: "tenant-456" });
  });

  it("asks before taking the place of an offline device", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const bodies: unknown[] = [];
    server.use(
      http.get("*/api/devices/login-code/:code", () =>
        HttpResponse.json({ kind: "pairing", name: "greenhouse" }),
      ),
      http.post("*/api/devices/pairing/:code/accept", async ({ request }) => {
        bodies.push(await request.json());
        return bodies.length === 1
          ? HttpResponse.json(
              {
                message:
                  "accepting the device replaces an offline device with the same identity and deletes its record",
                fields: { replace: "old-greenhouse" },
              },
              { status: 409 },
            )
          : HttpResponse.json(mockPairingAccepted());
      }),
      http.get("*/api/devices/:uid", () => HttpResponse.json(mockDevice())),
    );
    renderPage();

    await user.type(
      await screen.findByLabelText("Code from the device"),
      "99P7-ASC7{Enter}",
    );
    await user.click(await screen.findByRole("button", { name: "Accept" }));
    await user.click(
      await screen.findByRole("button", { name: "Replace old-greenhouse" }),
    );

    await waitFor(() => expect(bodies.at(-1)).toMatchObject({ replace: true }));
    expect(bodies[0]).not.toHaveProperty("replace");
  });

  it("asks for no code in a legacy namespace, whose command names the tenant", async () => {
    serveNamespace(true);
    renderPage();
    await waitFor(() =>
      expect(screen.getByText(/install\.sh/)).toHaveTextContent("TENANT_ID"),
    );
    expect(
      screen.queryByLabelText("Code from the device"),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: "Use a provisioning key" }),
    ).not.toBeInTheDocument();
  });
});

import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import React from "react";
import type { QueryClient } from "@tanstack/react-query";
import { http, HttpResponse } from "msw";
import { server, jsonWithTotal } from "@/tests/msw";
import type { Device } from "@/client";
import { createTestQueryClient, createTestWrapper } from "@/tests/wrapper";
import {
  mockDevice as mockDeviceFactory,
  mockProvisioningKey,
  mockNamespace,
} from "@/tests/factories";
import { seedAuthStore, VALID_JWT } from "@/tests/seedAuthStore";

vi.mock("@/components/common/CopyButton", async () => ({
  default: (await import("@/tests/mocks")).MockCopyButton,
}));

vi.mock("@/components/common/PlatformBadge", () => ({
  default: ({ platform }: { platform: string }) => <span>{platform}</span>,
}));

vi.mock("@/components/common/RestrictedAction", () => ({
  default: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

vi.mock("@/components/common/ActionDialog", () => ({
  default: () => null,
}));

const mockRequestAction = vi.fn();
let capturedOnSuccess: ((action: string) => void) | undefined;

vi.mock("@/hooks/useActionDialog", () => ({
  useActionDialog: (opts?: { onSuccess?: (action: string) => void }) => {
    capturedOnSuccess = opts?.onSuccess;
    return {
      action: undefined,
      actionKey: "closed",
      requestAction: mockRequestAction,
      close: vi.fn(),
      handleSuccess: vi.fn(),
    };
  },
}));

vi.mock("@/utils/date", () => ({
  formatRelative: () => "just now",
  formatDateFull: () => "Jan 15, 2024",
}));

const mockNavigate = vi.fn();

vi.mock("react-router-dom", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-router-dom")>();
  return {
    ...actual,
    useParams: () => ({ uid: "test-uid" }),
    useNavigate: () => mockNavigate,
  };
});

import DeviceDetails from "@/pages/DeviceDetails";
import TerminalManager from "@/components/terminal/TerminalManager";
import { useTerminalStore } from "@/stores/terminalStore";

function makeDevice(overrides: Partial<Device> = {}): Device {
  return mockDeviceFactory({
    uid: "test-uid",
    name: "my-device",
    status: "accepted",
    online: true,
    last_seen: "2024-01-15T10:00:00.000Z",
    created_at: "2023-06-01T08:00:00.000Z",
    info: {
      id: "ubuntu",
      pretty_name: "Ubuntu 22.04 LTS",
      arch: "x86_64",
      platform: "native",
      version: "0.14.0",
    },
    ...overrides,
  });
}

const setCustomFieldSpy = vi.fn();
const deleteCustomFieldSpy = vi.fn();

function setDevice(device: Device | null) {
  server.use(
    http.get("*/api/devices/:uid", () =>
      device ? HttpResponse.json(device) : HttpResponse.json(null),
    ),
  );
}

function renderPage() {
  return render(<DeviceDetails />, {
    wrapper: createTestWrapper({ initialEntries: ["/devices/test-uid"] }),
  });
}

function renderLinkedPage(queryClient?: QueryClient) {
  return render(
    <>
      <DeviceDetails />
      <TerminalManager />
    </>,
    {
      wrapper: createTestWrapper({
        initialEntries: ["/devices/test-uid?connect=true"],
        queryClient,
      }),
    },
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  seedAuthStore();
  setCustomFieldSpy.mockReset();
  deleteCustomFieldSpy.mockReset();
  server.use(
    http.get("*/api/devices/:uid", () => HttpResponse.json(null)),
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(mockNamespace()),
    ),
    http.get("*/api/auth/token/:tenant", () =>
      HttpResponse.json({ token: VALID_JWT, role: "owner" }),
    ),
    http.get("*/api/tags", () => HttpResponse.json([])),
    http.get("*/api/namespaces/provisioning-key", () => jsonWithTotal([], 0)),
    http.put(
      "*/api/devices/:uid",
      () => new HttpResponse(null, { status: 204 }),
    ),
    http.post("*/api/tags", () => new HttpResponse(null, { status: 204 })),
    http.post(
      "*/api/devices/:uid/tags/:name",
      () => new HttpResponse(null, { status: 204 }),
    ),
    http.delete(
      "*/api/devices/:uid/tags/:name",
      () => new HttpResponse(null, { status: 204 }),
    ),
    http.delete(
      "*/api/devices/:uid",
      () => new HttpResponse(null, { status: 204 }),
    ),
    http.put(
      "*/api/devices/:uid/custom_fields/:key",
      async ({ request, params }) => {
        setCustomFieldSpy({
          path: { uid: params.uid, key: params.key },
          body: await request.json(),
        });
        return new HttpResponse(null, { status: 204 });
      },
    ),
    http.delete("*/api/devices/:uid/custom_fields/:key", ({ params }) => {
      deleteCustomFieldSpy({
        path: { uid: params.uid, key: params.key },
      });
      return new HttpResponse(null, { status: 204 });
    }),
  );
  mockRequestAction.mockReset();
  mockNavigate.mockReset();
  capturedOnSuccess = undefined;
});

describe("DeviceDetails", () => {
  describe("device data", () => {
    beforeEach(() => {
      setDevice(makeDevice());
    });

    it("renders the device's fields", async () => {
      renderPage();
      expect(
        await screen.findByRole("heading", { name: "my-device" }),
      ).toBeInTheDocument();
      expect(screen.getByText("aa:bb:cc:dd:ee:ff")).toBeInTheDocument();
      expect(screen.getByText("Ubuntu 22.04 LTS")).toBeInTheDocument();
    });

    it("offers renaming to a role that may update devices", async () => {
      seedAuthStore({ role: "operator" });
      renderPage();

      expect(
        await screen.findByRole("button", { name: "Rename device" }),
      ).toBeInTheDocument();
    });

    it("hides renaming from an observer", async () => {
      seedAuthStore({ role: "observer" });
      renderPage();
      await screen.findByRole("heading", { name: "my-device" });

      expect(
        screen.queryByRole("button", { name: "Rename device" }),
      ).not.toBeInTheDocument();
    });

    it("names the source a keyless device registered through, linked to its activity", async () => {
      setDevice(makeDevice({ provisioning_key_id: "legacy-digest" }));
      server.use(
        http.get("*/api/namespaces/provisioning-key", () =>
          jsonWithTotal([
            mockProvisioningKey({
              id: "legacy-digest",
              name: "legacy",
              type: "legacy",
            }),
          ]),
        ),
      );

      renderPage();

      expect(
        await screen.findByRole("link", { name: "Tenant-only registration" }),
      ).toHaveAttribute(
        "href",
        "/devices/add/fleet/legacy-digest/activity",
      );
    });
  });

  describe("connection", () => {
    it.each([
      { proxied: true, shown: "Through a proxy" },
      { proxied: false, shown: "Direct" },
    ])(
      "shows $shown when the agent reports proxied: $proxied",
      async ({ proxied, shown }) => {
        const device = makeDevice();
        setDevice({ ...device, info: { ...device.info!, proxied } });
        renderPage();

        const connection = await screen.findByRole("definition", {
          name: "Connection",
        });
        expect(connection).toHaveTextContent(shown);
      },
    );

    it("leaves the item out for an agent that does not report it", async () => {
      setDevice(makeDevice());
      renderPage();

      await screen.findByRole("heading", { name: "my-device" });
      expect(screen.queryByText("Connection")).not.toBeInTheDocument();
    });
  });

  describe("custom fields section", () => {
    it("renders key-value pairs when custom fields are present", async () => {
      setDevice(
        makeDevice({ custom_fields: { env: "production", owner: "team-a" } }),
      );
      renderPage();
      expect(await screen.findByText("env:")).toBeInTheDocument();
      expect(screen.getByText("production")).toBeInTheDocument();
      expect(screen.getByText("owner:")).toBeInTheDocument();
      expect(screen.getByText("team-a")).toBeInTheDocument();
    });

    it("calls deleteDeviceCustomField when 'Yes' is clicked", async () => {
      const user = userEvent.setup();
      setDevice(
        makeDevice({
          custom_fields: { env: "production", owner: "team-a" },
        }),
      );
      renderPage();
      await screen.findByText("env:");

      const keyEl = screen.getByText("env:");
      const fieldRow = keyEl.closest("div")!.parentElement!;
      const xBtn = within(fieldRow).getByRole("button");
      await user.click(xBtn);
      await user.click(screen.getByText("Yes"));

      expect(deleteCustomFieldSpy).toHaveBeenCalledWith(
        expect.objectContaining({
          path: expect.objectContaining({ uid: "test-uid", key: "env" }),
        }),
      );
    });

    it("calls setDeviceCustomField when add form is submitted via Enter key", async () => {
      const user = userEvent.setup();
      setDevice(makeDevice({ custom_fields: {} }));
      renderPage();
      await screen.findByPlaceholderText("key");

      await user.type(screen.getByPlaceholderText("key"), "region");
      await user.type(screen.getByPlaceholderText("value"), "us-east{Enter}");

      expect(setCustomFieldSpy).toHaveBeenCalledWith(
        expect.objectContaining({
          path: expect.objectContaining({ uid: "test-uid", key: "region" }),
          body: { value: "us-east" },
        }),
      );
    });

    it("shows an error when trying to add a duplicate key", async () => {
      const user = userEvent.setup();
      setDevice(makeDevice({ custom_fields: { env: "production" } }));
      renderPage();
      await screen.findByPlaceholderText("key");

      await user.type(screen.getByPlaceholderText("key"), "env");
      await user.type(screen.getByPlaceholderText("value"), "staging{Enter}");

      expect(screen.getByText("This key already exists.")).toBeInTheDocument();
      expect(setCustomFieldSpy).not.toHaveBeenCalled();
    });
  });

  describe("action buttons delegate to useDeviceActions", () => {
    it.each([
      ["pending", /Accept/i, "accept"],
      ["pending", /Reject/i, "reject"],
      ["rejected", /Remove/i, "remove"],
      ["accepted", "Delete device", "remove"],
    ] as const)(
      "a %s device's %s button requests '%s'",
      async (status, buttonName, expectedAction) => {
        const user = userEvent.setup();
        setDevice(makeDevice({ status, online: status === "accepted" }));
        renderPage();

        await user.click(
          await screen.findByRole("button", { name: buttonName }),
        );

        expect(mockRequestAction).toHaveBeenCalledWith(
          expect.objectContaining({ uid: "test-uid" }),
          expectedAction,
        );
      },
    );
  });

  describe("onSuccess callback wiring", () => {
    it("navigates to /devices when onSuccess is called with action 'remove'", async () => {
      setDevice(makeDevice());
      renderPage();
      await screen.findByRole("heading", { name: "my-device" });

      expect(capturedOnSuccess).toBeDefined();
      capturedOnSuccess!("remove");

      expect(mockNavigate).toHaveBeenCalledWith("/devices");
    });

    it("does NOT navigate when onSuccess is called with a non-remove action", async () => {
      setDevice(makeDevice({ status: "pending", online: false }));
      renderPage();
      await screen.findByRole("heading", { name: "my-device" });

      expect(capturedOnSuccess).toBeDefined();
      capturedOnSuccess!("accept");

      expect(mockNavigate).not.toHaveBeenCalled();
    });
  });

  describe("connecting from a link", () => {
    beforeEach(() => {
      useTerminalStore.setState({ sessions: [], reconnectTarget: null });
      server.use(
        http.get("*/api/namespaces", () => jsonWithTotal([mockNamespace()])),
        http.get("*/api/ssh-identities", () => HttpResponse.json([])),
      );
    });

    it("opens the connect dialog for an online device", async () => {
      setDevice(makeDevice());
      renderLinkedPage();

      expect(
        await screen.findByRole("dialog", { name: "Connect" }),
      ).toBeInTheDocument();
    });

    it("leaves an offline device alone", async () => {
      setDevice(makeDevice({ online: false }));
      renderLinkedPage();

      await screen.findByRole("heading", { name: "my-device" });
      expect(
        screen.queryByRole("dialog", { name: "Connect" }),
      ).not.toBeInTheDocument();
    });

    it("does not ask again once the device is renamed", async () => {
      const user = userEvent.setup();
      const queryClient = createTestQueryClient();
      setDevice(makeDevice());
      renderLinkedPage(queryClient);

      const dialog = await screen.findByRole("dialog", { name: "Connect" });
      await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
      await waitFor(() =>
        expect(
          screen.queryByRole("dialog", { name: "Connect" }),
        ).not.toBeInTheDocument(),
      );

      setDevice(makeDevice({ name: "renamed" }));
      await queryClient.invalidateQueries();

      expect(
        await screen.findByRole("heading", { name: "renamed" }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("dialog", { name: "Connect" }),
      ).not.toBeInTheDocument();
    });
  });
});

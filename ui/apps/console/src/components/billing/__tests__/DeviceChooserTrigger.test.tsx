import { useIsFetching } from "@tanstack/react-query";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, it, expect, vi, beforeEach } from "vitest";
import type { Edition } from "@/env";
import { setEdition } from "@/tests/edition";
import { mockStats, mockNamespace } from "@/tests/factories";
import { server, jsonWithTotal } from "@/tests/msw";
import { seedAuthStore, VALID_JWT } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import DeviceChooserTrigger from "../DeviceChooserTrigger";

const CHOOSER = "Update account or select three devices";

function setupMocks({
  edition = "cloud",
  role = "owner",
  billingActive = false,
  registeredDevices = 4,
  nsLoading = false,
  statsLoading = false,
  namespaceNull = false,
}: {
  edition?: Edition;
  role?: "owner" | "observer";
  billingActive?: boolean;
  registeredDevices?: number;
  nsLoading?: boolean;
  statsLoading?: boolean;
  namespaceNull?: boolean;
} = {}) {
  setEdition(edition);
  seedAuthStore({ role, isAdmin: role === "owner" });

  if (statsLoading) {
    server.use(http.get("*/api/stats", () => new Promise(() => {})));
  } else {
    server.use(
      http.get("*/api/stats", () =>
        HttpResponse.json(mockStats({ registered_devices: registeredDevices })),
      ),
    );
  }

  if (nsLoading) {
    server.use(
      http.get("*/api/namespaces/:tenant", () => new Promise(() => {})),
    );
  } else if (namespaceNull) {
    server.use(
      http.get("*/api/namespaces/:tenant", () => HttpResponse.json(null)),
    );
  } else {
    server.use(
      http.get("*/api/namespaces/:tenant", () =>
        HttpResponse.json(
          mockNamespace({
            billing: billingActive
              ? {
                  customer_id: "cus_123",
                  subscription: {
                    id: "sub_123",
                    status: "active" as const,
                    current_period_end: 0,
                  },
                  created_at: "2024-01-01T00:00:00Z",
                  updated_at: "2024-01-01T00:00:00Z",
                }
              : null,
          }),
        ),
      ),
    );
  }
}

beforeEach(() => {
  vi.clearAllMocks();
  server.use(
    http.get("*/api/auth/token/:tenant", () =>
      HttpResponse.json({ token: VALID_JWT, role: "owner" }),
    ),
    http.get("*/api/billing/devices-most-used", () => HttpResponse.json([])),
    http.get("*/api/devices", () => jsonWithTotal([])),
  );
  setupMocks();
});

function renderTrigger() {
  return render(<DeviceChooserTrigger />, {
    wrapper: createTestWrapper({ initialEntries: ["/"] }),
  });
}

function RequestsLoading() {
  return <p>{useIsFetching()} requests loading</p>;
}

async function renderUntilSettled({ stillLoading = 0 } = {}) {
  render(
    <>
      <DeviceChooserTrigger />
      <RequestsLoading />
    </>,
    { wrapper: createTestWrapper({ initialEntries: ["/"] }) },
  );
  await screen.findByText(`${stillLoading} requests loading`);
  await act(() => import("../DeviceChooserDialog"));
}

describe("DeviceChooserTrigger", () => {
  describe("when edition isn't cloud", () => {
    it.each(["community", "enterprise"] as const)(
      "renders nothing without mounting the inner component for edition=%s",
      async (edition) => {
        setupMocks({ edition });
        await renderUntilSettled();
        expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      },
    );
  });

  describe("when edition=cloud but user lacks device:choose permission", () => {
    it("renders nothing", async () => {
      setupMocks({ role: "observer" });
      await renderUntilSettled();
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
  });

  describe("when edition=cloud, owner, billing is active", () => {
    it("renders nothing", async () => {
      setupMocks({ billingActive: true });
      await renderUntilSettled();
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
  });

  describe("when edition=cloud, owner, billing inactive, registered_devices=3 (boundary)", () => {
    it("renders nothing — limit is strictly greater than 3", async () => {
      setupMocks({ registeredDevices: 3 });
      await renderUntilSettled();
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
  });

  describe("when all conditions are met (cloud, owner, billing inactive, >3 devices)", () => {
    it("auto-opens the dialog on mount", async () => {
      renderTrigger();
      expect(
        await screen.findByRole("dialog", { name: CHOOSER }),
      ).toBeInTheDocument();
    });
  });

  describe("when namespace is still loading", () => {
    it("renders nothing even if stats indicate over-limit", async () => {
      setupMocks({ nsLoading: true, registeredDevices: 4 });
      await renderUntilSettled({ stillLoading: 1 });
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
  });

  describe("when stats are still loading", () => {
    it("renders nothing", async () => {
      setupMocks({ statsLoading: true });
      await renderUntilSettled({ stillLoading: 1 });
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
  });

  describe("when namespace returned is undefined", () => {
    it("renders nothing — billing is unknown until namespace resolves", async () => {
      setupMocks({ namespaceNull: true, registeredDevices: 4 });
      await renderUntilSettled();
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
  });

  describe("when the stats query settled with an error", () => {
    it("renders nothing — overLimit cannot be evaluated without stats", async () => {
      server.use(
        http.get("*/api/stats", () => HttpResponse.json({}, { status: 500 })),
      );
      await renderUntilSettled();
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
  });

  describe("dismissal", () => {
    it("hides the dialog after dismissal and does not re-open it in the same mount", async () => {
      const user = userEvent.setup();
      const { rerender } = renderTrigger();
      expect(
        await screen.findByRole("dialog", { name: CHOOSER }),
      ).toBeInTheDocument();
      await user.click(screen.getByRole("button", { name: "Cancel" }));
      await waitFor(() =>
        expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
      );

      rerender(<DeviceChooserTrigger />);
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });

    it("reopens the dialog on a fresh remount after conditions are still true", async () => {
      const user = userEvent.setup();
      const wrapper = createTestWrapper({ initialEntries: ["/"] });

      const { unmount } = render(<DeviceChooserTrigger />, { wrapper });
      expect(
        await screen.findByRole("dialog", { name: CHOOSER }),
      ).toBeInTheDocument();
      await user.click(screen.getByRole("button", { name: "Cancel" }));
      await waitFor(() =>
        expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
      );

      unmount();

      render(<DeviceChooserTrigger />, { wrapper });
      expect(
        await screen.findByRole("dialog", { name: CHOOSER }),
      ).toBeInTheDocument();
    });
  });
});

import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useState } from "react";
import { Route, Routes } from "react-router-dom";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { getLicenseQueryKey, getStatsQueryKey } from "@/client";
import { useAuthStore } from "@/stores/authStore";
import { useTerminalStore } from "@/stores/terminalStore";
import { setEdition } from "@/tests/edition";
import { mockLicense, mockNamespace, mockStats } from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { isInert } from "@/tests/inert";
import { server, jsonWithTotal } from "@/tests/msw";
import { seedAuthStore, VALID_JWT } from "@/tests/seedAuthStore";
import { createTestQueryClient, createTestWrapper } from "@/tests/wrapper";
import AppLayout from "../AppLayout";

vi.mock("asciinema-player", () => ({
  create: () => ({
    play: () => {},
    pause: () => {},
    dispose: () => {},
    getCurrentTime: () => 0,
    getDuration: () => 0,
    addEventListener: () => {},
  }),
}));

const viewport = await vi.hoisted(async () =>
  (await import("@/tests/viewport")).installViewport(),
);

beforeEach(() => {
  vi.clearAllMocks();
  viewport.wide = true;
  useTerminalStore.setState({ sessions: [], recordings: [] });
  setEdition("community");
  seedAuthStore();
  server.use(...defaultHandlers);
  server.use(
    http.get("*/api/namespaces", () => jsonWithTotal([])),
    http.get("*/api/auth/token/:tenant", () =>
      HttpResponse.json({ token: VALID_JWT, role: "owner" }),
    ),
    http.get("*/api/devices", () => jsonWithTotal([])),
  );
});

function renderLayout(path = "/") {
  return render(<AppLayout />, {
    wrapper: createTestWrapper({ initialEntries: [path] }),
  });
}

describe("AppLayout", () => {
  it("fetches no terminal theme files on load when the saved theme is the default", async () => {
    const requested: string[] = [];
    server.use(
      http.get("*/xterm-themes/:file", ({ params }) => {
        requested.push(String(params.file));
        return HttpResponse.json([]);
      }),
    );
    renderLayout();

    await screen.findAllByRole("button", { name: /account menu for/i });
    expect(requested).toEqual([]);
  });

  describe("Sidebar", () => {
    it("is hidden when there are no namespaces", async () => {
      renderLayout();
      await waitFor(() => {
        expect(
          screen.queryByRole("navigation", { name: "Main navigation" }),
        ).not.toBeInTheDocument();
      });
    });

    it.each([
      ["a wide", true],
      ["a narrow", false],
    ])(
      "keeps the account menu reachable in the admin console on %s window",
      async (_, desktop) => {
        viewport.wide = desktop;
        seedAuthStore({ isAdmin: true });
        setEdition("cloud");
        renderLayout("/admin/instance");

        const menus = await screen.findAllByRole("button", {
          name: /account menu for/i,
        });
        const reachable = menus.filter((menu) => !isInert(menu));
        expect(reachable).toHaveLength(1);
        if (desktop) expect(reachable[0]).toHaveTextContent("admin");
        else expect(reachable[0]).not.toHaveTextContent("admin");
      },
    );

    it("gives way to the admin bar across the top on admin routes", async () => {
      seedAuthStore({ isAdmin: true });
      setEdition("cloud");
      renderLayout("/admin/instance");
      expect(
        await screen.findByRole("link", { name: "Instance" }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("navigation", { name: "Main navigation" }),
      ).not.toBeInTheDocument();
    });
  });

  it.each(["/account/profile", "/preferences/appearance"])(
    "keeps the account menu reachable on %s without a namespace",
    async (path) => {
      renderLayout(path);

      expect(
        await screen.findByRole("button", { name: /account menu for/i }),
      ).toBeInTheDocument();
    },
  );

  describe("on the account pages", () => {
    beforeEach(() => {
      server.use(
        http.get("*/api/namespaces", () => jsonWithTotal([mockNamespace()])),
      );
    });

    it("covers the namespace navigation with the page frame", async () => {
      renderLayout("/account/profile");
      expect(
        await screen.findByRole("navigation", { name: "Main navigation" }),
      ).toHaveAttribute("inert");
    });

    it("moves the account menu out from under the frame", async () => {
      renderLayout("/account/profile");
      await screen.findByRole("navigation", { name: "Main navigation" });

      const menus = screen.getAllByRole("button", {
        name: /account menu for/i,
      });
      const reachable = menus.filter((menu) => !isInert(menu));
      expect(menus).toHaveLength(2);
      expect(reachable).toHaveLength(1);
    });

    it("leaves the navigation uncovered elsewhere", async () => {
      renderLayout("/dashboard");
      expect(
        await screen.findByRole("navigation", { name: "Main navigation" }),
      ).not.toHaveAttribute("inert");
      expect(
        screen.getAllByRole("button", { name: /account menu for/i }),
      ).toHaveLength(1);
    });
  });

  describe.each([
    [
      "a terminal",
      {
        sessions: [
          {
            id: "session-1",
            deviceUid: "device-uid",
            deviceName: "my-device",
            username: "root",
            password: "",
            state: "shown" as const,
            connectionStatus: "connected" as const,
          },
        ],
      },
    ],
    [
      "a recording",
      {
        recordings: [
          {
            id: "recording-1",
            sessionUid: "recording-1",
            seat: 0,
            title: "my-device",
            logs: "",
            filename: "my-device.cast",
            recorded: true,
            shown: true,
          },
        ],
      },
    ],
  ])("with %s shown", (_, windows) => {
    beforeEach(() => {
      server.use(
        http.get("*/api/namespaces", () => jsonWithTotal([mockNamespace()])),
      );
      useTerminalStore.setState(windows);
    });

    it("covers the desktop navigation with the frame", async () => {
      renderLayout("/devices");

      const nav = await screen.findByRole("navigation", {
        name: "Main navigation",
        hidden: true,
      });
      expect(isInert(nav)).toBe(true);
    });

    it("keeps the account menu reachable beside the tabs", async () => {
      renderLayout("/devices");

      const menus = await screen.findAllByRole("button", {
        name: /account menu for/i,
        hidden: true,
      });
      expect(menus.filter((menu) => !isInert(menu))).toHaveLength(1);
    });

    it("puts the window away when the logo is clicked on its own page", async () => {
      const user = userEvent.setup();
      renderLayout("/dashboard");

      await user.click(
        await screen.findByRole("link", { name: "ShellHub", hidden: true }),
      );

      await waitFor(() =>
        expect(
          screen.getByRole("navigation", { name: "Main navigation" }),
        ).not.toHaveAttribute("inert"),
      );
    });

    it("puts the window away when the admin logo is clicked on its own page", async () => {
      const user = userEvent.setup();
      seedAuthStore({ isAdmin: true });
      setEdition("cloud");
      renderLayout("/admin/instance");

      const adminTab = await screen.findByRole("tab", {
        name: /admin console/i,
      });
      expect(adminTab).toHaveAttribute("aria-selected", "false");

      await user.click(
        screen.getByRole("link", { name: "ShellHub", hidden: true }),
      );

      await waitFor(() =>
        expect(adminTab).toHaveAttribute("aria-selected", "true"),
      );
    });

    it("puts the window away when Account is picked on the account's own page", async () => {
      const user = userEvent.setup();
      renderLayout("/account/profile");

      const accountTab = await screen.findByRole("tab", { name: /account/i });
      expect(accountTab).toHaveAttribute("aria-selected", "false");

      const menu = (
        await screen.findAllByRole("button", {
          name: /account menu for/i,
          hidden: true,
        })
      ).find((button) => !isInert(button))!;
      await user.click(menu);
      await user.click(await screen.findByRole("button", { name: "Account" }));

      await waitFor(() =>
        expect(accountTab).toHaveAttribute("aria-selected", "true"),
      );
    });

    it("keeps the navigation drawer usable on a narrow window", async () => {
      const user = userEvent.setup();
      viewport.wide = false;
      renderLayout("/devices");
      await user.click(
        await screen.findByRole("button", { name: "Open navigation menu" }),
      );

      const nav = await screen.findByRole("navigation", {
        name: "Main navigation",
      });
      expect(isInert(nav)).toBe(false);
      expect(
        screen.getAllByRole("button", { name: /account menu for/i }),
      ).toHaveLength(1);
    });
  });

  it("mounts the page afresh when the namespace changes on the same path", async () => {
    function Page() {
      const [mountedIn] = useState(() => useAuthStore.getState().tenant);
      return <p>showing {mountedIn}</p>;
    }
    seedAuthStore({ tenant: "first-tenant" });
    render(
      <Routes>
        <Route element={<AppLayout />}>
          <Route path="/dashboard/map" element={<Page />} />
        </Route>
      </Routes>,
      { wrapper: createTestWrapper({ initialEntries: ["/dashboard/map"] }) },
    );
    expect(await screen.findByText("showing first-tenant")).toBeInTheDocument();

    await act(() => useAuthStore.setState({ tenant: "another-tenant" }));

    expect(
      await screen.findByText("showing another-tenant"),
    ).toBeInTheDocument();
  });

  describe("skip link", () => {
    it("points at the main landmark, which is focusable", async () => {
      renderLayout();
      const link = await screen.findByRole("link", {
        name: /skip to main content/i,
      });
      expect(link).toHaveAttribute("href", "#main-content");

      const main = screen.getByRole("main");
      expect(main).toHaveAttribute("id", "main-content");
      expect(main).toHaveAttribute("tabindex", "-1");
    });

    it("renders the skip link before the main content in the DOM", async () => {
      renderLayout();
      const link = await screen.findByRole("link", {
        name: /skip to main content/i,
      });
      const main = screen.getByRole("main");
      expect(
        link.compareDocumentPosition(main) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    });
  });

  describe("enterprise banners", () => {
    const LICENSE_EXPIRED = /your license has expired/i;
    const OVER_DEVICE_LIMIT = /reached your licensed device limit/i;

    function renderOverLicense() {
      const license = mockLicense({
        expired: true,
        features: { ...mockLicense().features, devices: 1 },
      });
      const stats = mockStats({ registered_devices: 2 });
      server.use(
        http.get("*/admin/api/license", () => HttpResponse.json(license)),
        http.get("*/api/stats", () => HttpResponse.json(stats)),
      );
      const queryClient = createTestQueryClient();
      queryClient.setQueryData(getLicenseQueryKey(), license);
      queryClient.setQueryData(getStatsQueryKey(), stats);
      seedAuthStore({ isAdmin: true });
      render(<AppLayout />, {
        wrapper: createTestWrapper({ queryClient, initialEntries: ["/"] }),
      });
    }

    it("warns about the license and the device limit in an enterprise instance", async () => {
      setEdition("enterprise");
      renderOverLicense();
      expect(await screen.findByText(LICENSE_EXPIRED)).toBeInTheDocument();
      expect(screen.getByText(OVER_DEVICE_LIMIT)).toBeInTheDocument();
    });

    it.each(["community", "cloud"] as const)(
      "does not mount the enterprise banners on a %s instance",
      async (edition) => {
        setEdition(edition);
        renderOverLicense();
        await screen.findByRole("tablist", { name: "Open views" });
        expect(screen.queryByText(LICENSE_EXPIRED)).not.toBeInTheDocument();
        expect(screen.queryByText(OVER_DEVICE_LIMIT)).not.toBeInTheDocument();
      },
    );
  });
});

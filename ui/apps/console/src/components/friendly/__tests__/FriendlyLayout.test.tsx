import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { Route, Routes } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useAuthStore } from "@/stores/authStore";
import { useTerminalStore } from "@/stores/terminalStore";
import { setEdition } from "@/tests/edition";
import { mockDevice, mockKeptTerminal, mockNamespace } from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { isInert } from "@/tests/inert";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore, VALID_JWT } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import FriendlyLayout from "../FriendlyLayout";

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

const recording = {
  id: "recording-1",
  sessionUid: "recording-1",
  seat: 0,
  title: "web-01",
  logs: "",
  filename: "web-01.cast",
  recorded: true,
  shown: true,
};

beforeEach(() => {
  viewport.wide = true;
  useTerminalStore.setState({ sessions: [], recordings: [] });
  setEdition("community");
  seedAuthStore();
  server.use(
    http.get("*/api/namespaces/provisioning-key", () => jsonWithTotal([])),
    ...defaultHandlers,
    http.get("*/api/namespaces", () => jsonWithTotal([mockNamespace()])),
    http.get("*/api/auth/token/:tenant", () =>
      HttpResponse.json({ token: VALID_JWT, role: "owner" }),
    ),
    http.get("*/api/devices", () =>
      jsonWithTotal([mockDevice({ uid: "web", name: "web-01" })]),
    ),
  );
});

function renderLayout(path: string) {
  return render(
    <Routes>
      <Route element={<FriendlyLayout />}>
        <Route path="*" element={<p>the page</p>} />
      </Route>
    </Routes>,
    { wrapper: createTestWrapper({ initialEntries: [path] }) },
  );
}

const navigation = () =>
  screen.findByRole("navigation", { name: "Main navigation" });

describe("FriendlyLayout", () => {
  it("marks the listed device as the current page instead of Devices", async () => {
    renderLayout("/devices/web");
    const nav = within(await navigation());

    expect(await nav.findByRole("link", { name: /web-01/ })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(nav.getByRole("link", { name: "Devices" })).not.toHaveAttribute(
      "aria-current",
    );
  });

  it("marks Devices for a device the sidebar does not list", async () => {
    renderLayout("/devices/other");
    const nav = within(await navigation());

    expect(await nav.findByRole("link", { name: "Devices" })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("keeps an open window listed after going back to the page", async () => {
    const user = userEvent.setup();
    useTerminalStore.setState({ recordings: [recording] });
    renderLayout("/sessions");
    const nav = within(await navigation());

    await user.click(
      await screen.findByRole("button", { name: "Back to the page" }),
    );

    expect(
      screen.queryByRole("button", { name: "Back to the page" }),
    ).not.toBeInTheDocument();
    await user.click(nav.getByRole("button", { name: "web-01" }));
    expect(
      await screen.findByRole("button", { name: "Back to the page" }),
    ).toBeInTheDocument();
  });

  it("lists an open recording apart from the terminals", async () => {
    useTerminalStore.setState({ recordings: [recording] });
    renderLayout("/sessions");
    const nav = within(await navigation());

    expect(await nav.findByText("Recordings")).toBeInTheDocument();
    expect(nav.queryByText("Active terminals")).not.toBeInTheDocument();
  });

  it("ends a terminal left running when it is closed from the sidebar", async () => {
    const user = userEvent.setup();
    let running = [mockKeptTerminal({ session: "left", device_name: "db-01" })];
    server.use(
      http.get("*/ws/ssh/sessions", () => HttpResponse.json(running)),
      http.post("*/ws/ssh/session/end", async ({ request }) => {
        const { session } = (await request.json()) as { session: string };
        running = running.filter((terminal) => terminal.session !== session);
        return new HttpResponse(null, { status: 200 });
      }),
    );
    renderLayout("/sessions");
    const nav = within(await navigation());

    await user.click(await nav.findByRole("button", { name: "Close db-01" }));

    await waitFor(() =>
      expect(nav.queryByText("Active terminals")).not.toBeInTheDocument(),
    );
  });

  it("puts the window away when a link to the page beneath is followed", async () => {
    const user = userEvent.setup();
    useTerminalStore.setState({ recordings: [recording] });
    renderLayout("/sessions");
    const nav = within(await navigation());

    await user.click(await nav.findByRole("link", { name: "Sessions" }));

    expect(useTerminalStore.getState().recordings[0].shown).toBe(false);
  });

  it("reaches the whole navigation from the bottom bar on a narrow window", async () => {
    const user = userEvent.setup();
    viewport.wide = false;
    renderLayout("/dashboard");

    await user.click(await screen.findByRole("button", { name: "More" }));

    const nav = within(await navigation());
    await user.click(await nav.findByRole("link", { name: "Team" }));
    expect(isInert(await navigation())).toBe(true);
  });

  it("stands without a sidebar for a user with no namespace, with the way back", async () => {
    server.use(http.get("*/api/namespaces", () => jsonWithTotal([])));
    renderLayout("/preferences/appearance");

    expect(
      await screen.findByRole("link", { name: "Get started" }),
    ).toHaveAttribute("href", "/dashboard");
    expect(
      screen.queryByRole("navigation", { name: "Main navigation" }),
    ).not.toBeInTheDocument();
  });

  it("switches namespace and reaches the account from one button", async () => {
    const user = userEvent.setup();
    server.use(
      http.get("*/api/namespaces", () =>
        jsonWithTotal([
          mockNamespace(),
          mockNamespace({ name: "factory", tenant_id: "tenant-2" }),
        ]),
      ),
    );
    renderLayout("/devices");

    await user.click(
      await screen.findByRole("button", { name: /^Namespace my-namespace/ }),
    );

    expect(
      screen.getByRole("button", { name: "my-namespace" }),
    ).toHaveAttribute("aria-current", "true");
    expect(screen.getByRole("button", { name: "Logout" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "factory" }));
    await waitFor(() =>
      expect(useAuthStore.getState().tenant).toBe("tenant-2"),
    );
  });
});

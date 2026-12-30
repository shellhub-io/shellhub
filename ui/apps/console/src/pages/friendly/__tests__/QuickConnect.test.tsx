import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http } from "msw";
import { Route, Routes } from "react-router-dom";
import { beforeEach, describe, expect, it } from "vitest";
import { useRecentDevicesStore } from "@/stores/recentDevicesStore";
import { useTerminalStore } from "@/stores/terminalStore";
import { mockDevice } from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import QuickConnect from "../QuickConnect";

function answerDevices(...devices: ReturnType<typeof mockDevice>[]) {
  server.use(http.get("*/api/devices", () => jsonWithTotal(devices)));
}

function renderBox() {
  return render(
    <Routes>
      <Route path="/dashboard" element={<QuickConnect />} />
      <Route path="/devices/off" element={<p>the offline device</p>} />
    </Routes>,
    { wrapper: createTestWrapper({ initialEntries: ["/dashboard"] }) },
  );
}

const box = () =>
  screen.getByRole("textbox", { name: "Open a device by name" });
const target = () => useTerminalStore.getState().reconnectTarget;

beforeEach(() => {
  useTerminalStore.setState({
    sessions: [],
    recordings: [],
    reconnectTarget: null,
  });
  useRecentDevicesStore.setState({ byTenant: {} });
  seedAuthStore();
  server.use(...defaultHandlers);
});

describe("QuickConnect", () => {
  it("connects to the first online match on Enter", async () => {
    const user = userEvent.setup();
    answerDevices(
      mockDevice({ uid: "off", name: "web-old", online: false }),
      mockDevice({ uid: "on", name: "web-new" }),
    );
    renderBox();

    await user.type(box(), "web");
    await screen.findByRole("button", { name: /web-new/ });
    await user.keyboard("{Enter}");

    expect(target()).toMatchObject({ deviceUid: "on" });
  });

  it("ignores Enter while the matches still answer an earlier text", async () => {
    const user = userEvent.setup();
    answerDevices(mockDevice({ uid: "on", name: "web-new" }));
    renderBox();

    await user.type(box(), "web");
    await screen.findByRole("button", { name: /web-new/ });
    await user.type(box(), "x{Enter}");

    expect(target()).toBeNull();
  });

  it("opens the page of an offline device", async () => {
    const user = userEvent.setup();
    answerDevices(mockDevice({ uid: "off", name: "web-old", online: false }));
    renderBox();

    await user.type(box(), "web");
    await user.click(await screen.findByRole("button", { name: /web-old/ }));

    expect(target()).toBeNull();
    expect(await screen.findByText("the offline device")).toBeInTheDocument();
  });

  it("says when no device has that name", async () => {
    const user = userEvent.setup();
    answerDevices();
    renderBox();

    await user.type(box(), "nope");

    expect(await screen.findByRole("status")).toHaveTextContent(
      "No device is called “nope”.",
    );
  });
});

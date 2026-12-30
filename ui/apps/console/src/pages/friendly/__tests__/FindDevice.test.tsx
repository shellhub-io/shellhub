import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { Route, Routes, useParams } from "react-router-dom";
import { beforeEach, describe, expect, it } from "vitest";
import { useActiveTerminalsStore } from "@/stores/activeTerminalsStore";
import { useTerminalStore } from "@/stores/terminalStore";
import { mockDevice, mockKeptTerminal } from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import FindDevice from "../FindDevice";

function answerDevices(...devices: ReturnType<typeof mockDevice>[]) {
  server.use(http.get("*/api/devices", () => jsonWithTotal(devices)));
}

function DevicePage() {
  return <p>the page of {useParams().uid}</p>;
}

function renderBox() {
  return render(
    <Routes>
      <Route path="/dashboard" element={<FindDevice />} />
      <Route path="/devices/:uid" element={<DevicePage />} />
    </Routes>,
    { wrapper: createTestWrapper({ initialEntries: ["/dashboard"] }) },
  );
}

const box = () =>
  screen.getByRole("textbox", { name: "Find a device by name" });

beforeEach(() => {
  useActiveTerminalsStore.getState().setLimit(5);
  useTerminalStore.setState({
    sessions: [],
    recordings: [],
    reconnectTarget: null,
    closedUids: [],
  });
  seedAuthStore();
  server.use(...defaultHandlers);
});

describe("FindDevice", () => {
  it("opens the page of the first match on Enter, without connecting", async () => {
    const user = userEvent.setup();
    answerDevices(
      mockDevice({ uid: "new", name: "web-new" }),
      mockDevice({ uid: "old", name: "web-old" }),
    );
    renderBox();

    await user.type(box(), "web");
    await screen.findByRole("button", { name: /web-new/ });
    await user.keyboard("{Enter}");

    expect(await screen.findByText("the page of new")).toBeInTheDocument();
    expect(useTerminalStore.getState().reconnectTarget).toBeNull();
  });

  it("ignores Enter while the matches still answer an earlier text", async () => {
    const user = userEvent.setup();
    answerDevices(mockDevice({ uid: "on", name: "web-new" }));
    renderBox();

    await user.type(box(), "web");
    await screen.findByRole("button", { name: /web-new/ });
    await user.type(box(), "x{Enter}");

    expect(box()).toBeInTheDocument();
  });

  it("goes back to a terminal open in this tab", async () => {
    const user = userEvent.setup();
    const { open, minimizeAll } = useTerminalStore.getState();
    open({
      deviceUid: "d1",
      deviceName: "edge-1",
      username: "ana",
      password: "",
    });
    open({
      deviceUid: "d1",
      deviceName: "edge-1",
      username: "root",
      password: "",
    });
    minimizeAll();
    renderBox();

    expect(screen.getByText("ana@edge-1")).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", {
        name: "Back to the terminal on edge-1 as root",
      }),
    );

    expect(
      useTerminalStore.getState().sessions.find((s) => s.state === "shown"),
    ).toMatchObject({ username: "root" });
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

  it("goes back to a terminal left running by a tab that closed", async () => {
    const user = userEvent.setup();
    server.use(
      http.get("*/ws/ssh/sessions", () =>
        HttpResponse.json([mockKeptTerminal({ session: "left" })]),
      ),
    );
    renderBox();

    await user.click(
      await screen.findByRole("button", {
        name: "Back to the terminal on web-01 as root",
      }),
    );

    expect(useTerminalStore.getState().sessions).toEqual([
      expect.objectContaining({ sessionUid: "left", state: "shown" }),
    ]);
  });

  it("asks before taking a terminal open in another browser", async () => {
    const user = userEvent.setup();
    server.use(
      http.get("*/ws/ssh/sessions", () =>
        HttpResponse.json([mockKeptTerminal({ attached: true })]),
      ),
    );
    renderBox();

    await user.click(
      await screen.findByRole("button", { name: /^Back to the terminal/ }),
    );

    expect(
      await screen.findByRole("dialog", { name: "Take over this terminal?" }),
    ).toBeInTheDocument();
    expect(useTerminalStore.getState().sessions).toEqual([]);
  });

  it("does not bring back a terminal just closed in this tab", async () => {
    server.use(
      http.get("*/ws/ssh/sessions", () =>
        HttpResponse.json([
          mockKeptTerminal({ session: "closed", device_name: "web-01" }),
          mockKeptTerminal({ session: "left", device_name: "db-01" }),
        ]),
      ),
    );
    const { open, setConnectionStatus, close } = useTerminalStore.getState();
    open(
      {
        deviceUid: "device-1",
        deviceName: "web-01",
        username: "root",
        password: "",
        sessionUid: "closed",
      },
      "window",
    );
    setConnectionStatus("window", "connected");
    close("window");
    renderBox();

    await screen.findByRole("button", { name: /db-01/ });
    expect(
      screen.queryByRole("button", { name: /web-01/ }),
    ).not.toBeInTheDocument();
  });

  it("lists as many terminals as this browser is set to and counts the rest", async () => {
    useActiveTerminalsStore.getState().setLimit(2);
    server.use(
      http.get("*/ws/ssh/sessions", () =>
        HttpResponse.json(
          ["one", "two", "three"].map((session) =>
            mockKeptTerminal({ session, device: session }),
          ),
        ),
      ),
    );
    renderBox();

    expect(
      await screen.findByRole("button", { name: "1 more" }),
    ).toBeInTheDocument();
    expect(
      screen.getAllByRole("button", { name: /^Back to the terminal/ }),
    ).toHaveLength(2);
  });
});

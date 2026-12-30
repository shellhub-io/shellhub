import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http } from "msw";
import { Route, Routes, useParams } from "react-router-dom";
import { beforeEach, describe, expect, it } from "vitest";
import { useTerminalStore } from "@/stores/terminalStore";
import { mockDevice } from "@/tests/factories";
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
  useTerminalStore.setState({
    sessions: [],
    recordings: [],
    reconnectTarget: null,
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
});

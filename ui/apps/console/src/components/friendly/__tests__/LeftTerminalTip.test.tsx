import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import { useLeftTerminalTipStore } from "@/stores/leftTerminalTipStore";
import { useTerminalStore } from "@/stores/terminalStore";
import { server } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import FriendlyTabs from "../FriendlyTabs";

function openTerminal(id: string) {
  act(() => {
    const { open, setConnectionStatus } = useTerminalStore.getState();
    open({ deviceUid: id, deviceName: id, username: "root", password: "" }, id);
    setConnectionStatus(id, "connected");
  });
}

function renderTabs() {
  const user = userEvent.setup();
  render(<FriendlyTabs onMore={() => {}} />, {
    wrapper: createTestWrapper({ initialEntries: ["/dashboard"] }),
  });
  return user;
}

beforeEach(() => {
  localStorage.clear();
  useLeftTerminalTipStore.setState({ learned: false });
  useTerminalStore.setState({ sessions: [], recordings: [], windowOrder: [] });
  server.use(http.get("*/ws/ssh/sessions", () => HttpResponse.json([])));
});

describe("LeftTerminalTip", () => {
  it("says a terminal is still open once the user leaves it for a page", async () => {
    const user = renderTabs();
    openTerminal("web-01");
    expect(screen.queryByText(/is still open/)).not.toBeInTheDocument();

    await user.click(screen.getByRole("link", { name: "Devices" }));

    expect(screen.getByText("web-01 is still open")).toBeInTheDocument();
  });

  it("does not come back after Got it", async () => {
    const user = renderTabs();
    openTerminal("web-01");
    await user.click(screen.getByRole("link", { name: "Devices" }));
    await user.click(screen.getByRole("button", { name: "Got it" }));

    openTerminal("db-01");
    await user.click(screen.getByRole("link", { name: "Home" }));

    expect(screen.queryByText(/is still open/)).not.toBeInTheDocument();
  });

  it("goes away when the terminal is closed", async () => {
    const user = renderTabs();
    openTerminal("web-01");
    await user.click(screen.getByRole("link", { name: "Devices" }));

    act(() => useTerminalStore.getState().close("web-01"));

    expect(screen.queryByText(/is still open/)).not.toBeInTheDocument();
  });

  it("stays quiet when one terminal is left for another", () => {
    renderTabs();
    openTerminal("web-01");
    openTerminal("db-01");

    expect(screen.queryByText(/is still open/)).not.toBeInTheDocument();
  });
});

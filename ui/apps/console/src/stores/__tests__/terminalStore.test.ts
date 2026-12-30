import { describe, it, expect, beforeEach, vi } from "vitest";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { orderedWindows, useTerminalStore } from "../terminalStore";

function openTerminal() {
  useTerminalStore.getState().open({
    deviceUid: "dev-1",
    deviceName: "dev-1",
    username: "root",
    password: "",
  });
  return useTerminalStore.getState().sessions.at(-1)!.id;
}

const recording = {
  id: "session-1",
  sessionUid: "session-1",
  seat: 0,
  title: "dev-1",
  logs: "cast",
  filename: "dev-1.cast",
  recorded: true,
};

const shownRecordings = () =>
  useTerminalStore
    .getState()
    .recordings.filter((r) => r.shown)
    .map((r) => r.id);

beforeEach(() => {
  useTerminalStore.setState({
    sessions: [],
    recordings: [],
    windowOrder: [],
    restoreAfterNavigation: null,
    reconnectTarget: null,
  });
});

describe("terminalStore connect", () => {
  it("asks for a connection to a device with no open terminal", () => {
    useTerminalStore.getState().connect("dev-1", "zurich-1");

    expect(useTerminalStore.getState().reconnectTarget).toEqual({
      deviceUid: "dev-1",
      deviceName: "zurich-1",
    });
  });

  it("brings back the device's open terminal instead of connecting again", () => {
    const id = openTerminal();
    useTerminalStore.getState().minimizeAll();

    useTerminalStore.getState().connect("dev-1", "dev-1");

    const { sessions, reconnectTarget } = useTerminalStore.getState();
    expect(sessions.find((s) => s.id === id)?.state).toBe("shown");
    expect(reconnectTarget).toBeNull();
  });
});

describe("terminalStore containers", () => {
  const device = { uid: "dev-1", name: "dev-1" };
  const enter = (id: string) => {
    useTerminalStore.getState().enterContainer(device, { id, name: id });
    return useTerminalStore.getState().sessions;
  };

  it("opens one terminal for each container, and brings back one that is open", () => {
    enter("web");
    enter("db");
    const sessions = enter("web");

    expect(sessions.map((s) => [s.container?.name, s.state])).toEqual([
      ["web", "shown"],
      ["db", "minimized"],
    ]);
  });

  it("keeps a container's log apart from its terminal", () => {
    enter("web");
    useTerminalStore
      .getState()
      .enterContainer(device, { id: "web", name: "web", logs: true });

    expect(
      useTerminalStore.getState().sessions.map((s) => !!s.container?.logs),
    ).toEqual([false, true]);
  });

  it("does not take a container's terminal for the device's", () => {
    enter("web");
    useTerminalStore.getState().connect("dev-1", "dev-1");

    expect(useTerminalStore.getState().reconnectTarget).toEqual({
      deviceUid: "dev-1",
      deviceName: "dev-1",
    });
  });

  it("opens a container's terminal again in its place, without asking for a login", () => {
    const [{ id }] = enter("web");
    useTerminalStore.getState().setConnectionStatus(id, "disconnected");
    useTerminalStore.getState().closeAndReconnect(id);

    const { sessions, windowOrder, reconnectTarget } =
      useTerminalStore.getState();
    expect(sessions).toHaveLength(1);
    expect(sessions[0]).toMatchObject({
      connectionStatus: "connecting",
      container: { name: "web" },
    });
    expect(sessions[0].id).not.toBe(id);
    expect(windowOrder).toEqual([sessions[0].id]);
    expect(reconnectTarget).toBeNull();
  });
});

describe("terminalStore pending restore", () => {
  it("leaves the pending terminal put away when another one is named", () => {
    const id = openTerminal();
    const { minimizeAll, setRestoreAfterNavigation, showPendingRestore } =
      useTerminalStore.getState();
    minimizeAll();
    setRestoreAfterNavigation(id);

    expect(showPendingRestore("another")).toBe(false);

    expect(useTerminalStore.getState().sessions[0].state).toBe("minimized");
    expect(useTerminalStore.getState().restoreAfterNavigation).toBe(id);
  });

  it("shows the pending terminal once and clears the restore", () => {
    const id = openTerminal();
    const { minimizeAll, setRestoreAfterNavigation, showPendingRestore } =
      useTerminalStore.getState();
    minimizeAll();
    setRestoreAfterNavigation(id);

    expect(showPendingRestore(id)).toBe(true);

    expect(useTerminalStore.getState().sessions[0].state).toBe("shown");
    expect(useTerminalStore.getState().restoreAfterNavigation).toBeNull();
    expect(useTerminalStore.getState().showPendingRestore(id)).toBe(false);
  });
});

describe("terminalStore recordings", () => {
  it("puts the terminals away when a recording opens", () => {
    openTerminal();

    useTerminalStore.getState().openRecording(recording);

    expect(useTerminalStore.getState().sessions[0].state).toBe("minimized");
    expect(shownRecordings()).toEqual(["session-1"]);
  });

  it("brings an open recording forward instead of opening it twice", () => {
    const { openRecording, minimizeAll } = useTerminalStore.getState();
    openRecording(recording);
    minimizeAll();

    openRecording(recording);

    expect(useTerminalStore.getState().recordings).toHaveLength(1);
    expect(shownRecordings()).toEqual(["session-1"]);
  });

  it("puts the recording away when a terminal comes forward", () => {
    const id = openTerminal();
    useTerminalStore.getState().openRecording(recording);

    useTerminalStore.getState().restore(id);

    expect(shownRecordings()).toEqual([]);
  });

  it("puts the recording away with everything else", () => {
    useTerminalStore.getState().openRecording(recording);

    useTerminalStore.getState().minimizeAll();

    expect(shownRecordings()).toEqual([]);
  });
});

describe("terminalStore window order", () => {
  const order = () => orderedWindows(useTerminalStore.getState());

  it("lines terminals and recordings up in the order they opened", () => {
    const terminal = openTerminal();
    useTerminalStore.getState().openRecording(recording);

    expect(order()).toEqual([terminal, "session-1"]);
  });

  it("moves a recording in front of a terminal", () => {
    const terminal = openTerminal();
    useTerminalStore.getState().openRecording(recording);

    useTerminalStore.getState().moveWindow("session-1", 0);

    expect(order()).toEqual(["session-1", terminal]);
  });

  it("drops a closed window from the order, so reopening it goes to the end", () => {
    const { openRecording, closeRecording } = useTerminalStore.getState();
    openRecording(recording);
    const terminal = openTerminal();

    closeRecording("session-1");
    openRecording(recording);

    expect(order()).toEqual([terminal, "session-1"]);
  });

  it("drops a closed terminal from the stored order", () => {
    const first = openTerminal();
    const second = openTerminal();

    useTerminalStore.getState().close(first);

    expect(useTerminalStore.getState().windowOrder).toEqual([second]);
  });

  it("drops a terminal closed to reconnect from the stored order", () => {
    const first = openTerminal();
    const second = openTerminal();

    useTerminalStore.getState().closeAndReconnect(first);

    expect(useTerminalStore.getState().windowOrder).toEqual([second]);
  });

  it("puts a new window after every open one, even those missing from the stored order", () => {
    const earlier = openTerminal();
    useTerminalStore.setState({ windowOrder: [] });

    const later = openTerminal();

    expect(order()).toEqual([earlier, later]);
  });
});

describe("terminalStore after a page reload", () => {
  beforeEach(() => seedAuthStore({ userId: "user-a" }));

  async function reloaded() {
    vi.resetModules();
    return (await import("../terminalStore")).useTerminalStore;
  }

  function startedTerminal(deviceUid: string, sessionUid: string) {
    useTerminalStore.getState().open({
      deviceUid,
      deviceName: deviceUid,
      username: "root",
      password: "secret",
      privateKey: "private",
      passphrase: "phrase",
      fingerprint: "fp",
      publicKeyLine: "ssh-ed25519 AAAA",
      record: true,
      tenant: "tenant-a",
    });
    const { id } = useTerminalStore.getState().sessions.at(-1)!;
    useTerminalStore.getState().setSessionUid(id, sessionUid);
    useTerminalStore.getState().setConnectionStatus(id, "connected");
    return id;
  }

  beforeEach(() => sessionStorage.clear());

  it("starts with no terminals in a tab that kept none", async () => {
    const store = await reloaded();

    expect(store.persist.hasHydrated()).toBe(true);
    expect(store.getState().sessions).toEqual([]);
  });

  it("brings back only the started terminals, without their credentials or the recordings", async () => {
    const id = startedTerminal("dev-1", "uid-1");
    openTerminal();
    useTerminalStore.getState().openRecording(recording);

    const store = await reloaded();

    expect(store.getState().sessions).toEqual([
      {
        id,
        deviceUid: "dev-1",
        deviceName: "dev-1",
        username: "root",
        password: "",
        record: true,
        tenant: "tenant-a",
        sessionUid: "uid-1",
        state: "minimized",
        owner: "user-a",
        connectionStatus: "connecting",
      },
    ]);
    expect(store.getState().recordings).toEqual([]);
  });

  it("brings back a container's log, which the server never gave a session", async () => {
    useTerminalStore
      .getState()
      .enterContainer(
        { uid: "dev-1", name: "dev-1" },
        { id: "aa", name: "web", logs: true },
      );

    const store = await reloaded();

    expect(store.getState().sessions).toMatchObject([
      {
        deviceUid: "dev-1",
        container: { id: "aa", name: "web", logs: true },
        connectionStatus: "connecting",
      },
    ]);
  });

  it("leaves out a terminal that already ended", async () => {
    const id = startedTerminal("dev-1", "uid-1");
    useTerminalStore.getState().setConnectionStatus(id, "disconnected");

    const store = await reloaded();

    expect(store.getState().sessions).toEqual([]);
  });

  it("brings the terminals back in their order, the shown one shown, connecting", async () => {
    const first = startedTerminal("dev-1", "uid-1");
    const second = startedTerminal("dev-2", "uid-2");
    useTerminalStore.getState().moveWindow(second, 0);
    useTerminalStore.getState().restore(first);

    const store = await reloaded();

    expect(orderedWindows(store.getState())).toEqual([second, first]);
    expect(
      store.getState().sessions.map((s) => [s.id, s.state, s.connectionStatus]),
    ).toEqual([
      [first, "shown", "connecting"],
      [second, "minimized", "connecting"],
    ]);
  });
});

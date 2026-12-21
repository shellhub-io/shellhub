import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { useCommandPaletteStore } from "@/stores/commandPaletteStore";
import { useRecordingsStore } from "@/stores/recordingsStore";
import { useTerminalStore, type TerminalSession } from "@/stores/terminalStore";
import { setEdition } from "@/tests/edition";
import {
  mockLegacyNamespace,
  mockNamespace,
  mockRecordingMeta,
} from "@/tests/factories";
import {
  attach,
  FakeWebSocket,
  droppedAndResumed,
  drop,
  output,
  receive,
  resumeAnswers,
  startSession,
} from "@/tests/fakeWebSocket";
import { defaultHandlers } from "@/tests/handlers";
import { server } from "@/tests/msw";
import { NamespaceModeProbe } from "@/tests/NamespaceModeProbe";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import { WS_KIND } from "../terminalConnection";

const SESSION_UID = "session-uid";

const recorderCreation = vi.hoisted(() => ({
  created: Promise.resolve<unknown>(undefined),
  finish: (_: unknown) => {},
  count: 0,
}));

// eslint-disable-next-line conventions/no-own-module-mock -- jsdom has no Origin Private File System, the recordings store
vi.mock("@/utils/recordings", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/utils/recordings")>()),
  OpfsCastRecorder: {
    create: () => {
      recorderCreation.count += 1;
      return recorderCreation.created;
    },
  },
  listRecordings: vi.fn(async () => []),
}));

class FakeRecorder {
  sessionUid?: string;
  discarded = false;
  recorded = "";
  setSessionUid(uid: string) {
    this.sessionUid = uid;
  }

  start() {}
  recordOutput(text: string) {
    this.recorded += text;
  }

  recordResize() {}
  async discard() {
    this.discarded = true;
  }

  async finish() {
    return mockRecordingMeta({ sessionUid: this.sessionUid });
  }
}

const { default: TerminalInstance } = await import("../TerminalInstance");

function makeSession(
  overrides: Partial<TerminalSession> = {},
): TerminalSession {
  return {
    id: "session-1",
    deviceUid: "device-uid",
    deviceName: "my-device",
    username: "root",
    password: "secret",
    state: "shown",
    connectionStatus: "connecting",
    ...overrides,
  };
}

function renderTerminal(overrides: Partial<TerminalSession> = {}) {
  return render(<TerminalInstance session={makeSession(overrides)} visible />, {
    wrapper: createTestWrapper({ initialEntries: ["/devices"] }),
  });
}

async function openTerminal(overrides: Partial<TerminalSession> = {}) {
  const { unmount } = renderTerminal(overrides);
  const ws = await vi.waitUntil(() => FakeWebSocket.opened[0]);
  return { ws, unmount };
}

async function endedOnTheServer() {
  const { ws } = await openTerminal();
  startSession(ws, SESSION_UID);
  resumeAnswers(() => HttpResponse.json(null, { status: 404 }));
  drop(ws);
  return screen.findByRole("alert");
}

async function startRecording(ws: FakeWebSocket) {
  const recorder = new FakeRecorder();
  startSession(ws, SESSION_UID);
  recorderCreation.finish(recorder);
  await vi.waitFor(() => expect(recorder.sessionUid).toBe(SESSION_UID));
}

async function expectRecordingNotice(sessionUid: string) {
  await vi.waitFor(() =>
    expect(useRecordingsStore.getState().notice?.sessionUid).toBe(sessionUid),
  );
}

beforeEach(() => {
  vi.stubGlobal("WebSocket", FakeWebSocket);
  server.use(
    ...defaultHandlers,
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(mockNamespace()),
    ),
    http.post("*/ws/ssh/session", () => HttpResponse.json({ token: "t" })),
  );
  seedAuthStore();
  setEdition("community");
  useTerminalStore.setState({ sessions: [makeSession()] });
  useRecordingsStore.setState({ notice: null });
  useCommandPaletteStore.setState({ view: null });
  recorderCreation.count = 0;
  recorderCreation.created = new Promise((resolve) => {
    recorderCreation.finish = resolve;
  });
});

afterEach(() => {
  vi.unstubAllGlobals();
  FakeWebSocket.reset();
});

describe("TerminalInstance", () => {
  it("tells an observer their role is the reason, and offers no retry", async () => {
    seedAuthStore({ role: "observer" });
    server.use(
      http.post("*/ws/ssh/session", () =>
        HttpResponse.json(null, { status: 403 }),
      ),
    );
    renderTerminal();

    const banner = await screen.findByRole("alert");

    expect(banner).toHaveTextContent(
      "Your role does not allow connecting to devices.",
    );
    expect(
      screen.queryByRole("button", { name: "Retry" }),
    ).not.toBeInTheDocument();
  });

  it("offers a retry when the session fails for any other reason", async () => {
    server.use(
      http.post("*/ws/ssh/session", () =>
        HttpResponse.json(null, { status: 500 }),
      ),
    );
    renderTerminal();

    const banner = await screen.findByRole("alert");

    expect(banner).toHaveTextContent("Connection failed");
    expect(screen.getByRole("button", { name: "Retry" })).toBeInTheDocument();
  });

  it("points to the Resume dialog when the account keeps as many terminals as it can", async () => {
    const user = userEvent.setup();
    server.use(
      http.post("*/ws/ssh/session", () =>
        HttpResponse.json(
          { error: "the account keeps as many terminals as it can" },
          { status: 409 },
        ),
      ),
    );
    renderTerminal();

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Too many terminals",
    );
    await user.click(screen.getByRole("button", { name: "Resume a terminal" }));

    expect(useCommandPaletteStore.getState().view).toBe("resume");
  });

  it("says the shell ended when the server no longer keeps it", async () => {
    expect(await endedOnTheServer()).toHaveTextContent("Shell ended");
  });

  it("offers a new terminal on the same device once the shell ended", async () => {
    const user = userEvent.setup();
    await endedOnTheServer();

    await user.click(screen.getByRole("button", { name: "New terminal" }));

    expect(useTerminalStore.getState().reconnectTarget).toMatchObject({
      deviceUid: "device-uid",
    });
  });

  it("does not offer firewall or policy advice for a terminal that has ended", async () => {
    setEdition("cloud");
    const { ws } = await openTerminal();

    receive(ws, WS_KIND.ERROR, "failed to find the terminal");

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "The session has ended.",
    );
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
  });

  it("gives a legacy namespace's advice when its namespace loads after the terminal opened", async () => {
    setEdition("enterprise");
    server.use(
      http.get("*/api/namespaces/:tenant", () =>
        HttpResponse.json(mockLegacyNamespace()),
      ),
    );
    render(
      <>
        <TerminalInstance session={makeSession()} visible />
        <NamespaceModeProbe />
      </>,
      { wrapper: createTestWrapper({ initialEntries: ["/devices"] }) },
    );
    const ws = await vi.waitUntil(() => FakeWebSocket.opened[0]);
    await screen.findByText("mode: legacy");

    receive(ws, WS_KIND.ERROR, "failed to connect to device");

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "A firewall rule may be blocking this connection.",
    );
  });

  it("shows the terminal is reconnecting until the server reattaches it", async () => {
    const { ws } = await openTerminal();
    startSession(ws, SESSION_UID);

    const resumed = await droppedAndResumed(ws);

    expect(await screen.findByRole("status")).toHaveTextContent(
      "Reconnecting…",
    );
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    attach(resumed, 0);
    await vi.waitFor(() =>
      expect(screen.queryByRole("status")).not.toBeInTheDocument(),
    );
    expect(useTerminalStore.getState().sessions[0].connectionStatus).toBe(
      "connected",
    );
  });

  it("stops and offers to open it again when another tab takes its session", async () => {
    const { ws } = await openTerminal();
    startSession(ws, SESSION_UID);
    const resumed = await droppedAndResumed(ws);
    attach(resumed, 0);

    receive(resumed, WS_KIND.ERROR, "the terminal was opened somewhere else");
    drop(resumed);

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "This terminal was opened in another tab or window.",
    );
    expect(screen.getByRole("button", { name: "Retry" })).toBeInTheDocument();
    expect(FakeWebSocket.opened).toHaveLength(2);
  });

  it("asks to switch back to the device's namespace while the resume is refused", async () => {
    const { ws } = await openTerminal();
    startSession(ws, SESSION_UID);
    resumeAnswers(() => HttpResponse.json(null, { status: 403 }));

    drop(ws);

    await vi.waitFor(() =>
      expect(screen.getByRole("status")).toHaveTextContent(
        "Switch back to this device's namespace to resume.",
      ),
    );
  });

  it("tells the server the terminal was closed on purpose before closing its socket", async () => {
    const { ws, unmount } = await openTerminal();

    useTerminalStore.getState().close("session-1");
    unmount();

    expect(ws.wire).toEqual([{ kind: WS_KIND.CLOSE }, "close"]);
  });

  it("closes the socket without telling the server when the terminal is still open", async () => {
    const { ws, unmount } = await openTerminal();

    unmount();

    expect(ws.wire).toEqual(["close"]);
  });

  it("keeps the session id on a recording that starts after the session does", async () => {
    const { ws, unmount } = await openTerminal({ record: true });

    await startRecording(ws);
    useTerminalStore.getState().close("session-1");
    unmount();

    await expectRecordingNotice(SESSION_UID);
  });

  it("finishes the recording when the server ends the terminal with an error, before the socket closes", async () => {
    const { ws } = await openTerminal({ record: true });

    await startRecording(ws);
    receive(ws, WS_KIND.ERROR, "failed to connect to device");

    await expectRecordingNotice(SESSION_UID);
  });

  it("keeps recording across a reconnect", async () => {
    const { ws } = await openTerminal({ record: true });
    await startRecording(ws);

    const resumed = await droppedAndResumed(ws);
    attach(resumed, 0);

    expect(useRecordingsStore.getState().notice).toBeNull();
    expect(recorderCreation.count).toBe(1);
    receive(resumed, WS_KIND.ERROR, "failed to find the terminal");
    await expectRecordingNotice(SESSION_UID);
  });

  it("discards a recording that starts after the terminal ended", async () => {
    const { ws } = await openTerminal({ record: true });
    const recorder = new FakeRecorder();

    ws.onopen?.();
    receive(ws, WS_KIND.ERROR, "failed to connect to device");
    recorderCreation.finish(recorder);

    await vi.waitFor(() => expect(recorder.discarded).toBe(true));
  });
  it("keeps the session uid, so a reload can resume the session", async () => {
    const { ws } = await openTerminal();

    startSession(ws, SESSION_UID);

    expect(useTerminalStore.getState().sessions[0].sessionUid).toBe(
      SESSION_UID,
    );
  });

  describe("restored after a page reload", () => {
    const restored = { sessionUid: "kept-uid", password: "" };

    it("resumes its session instead of starting a new one", async () => {
      const requests = resumeAnswers(() =>
        HttpResponse.json({ token: "resumed" }),
      );

      const { ws } = await openTerminal(restored);

      expect(requests).toEqual([{ session: "kept-uid" }]);
      expect(ws.query.get("token")).toBe("resumed");
    });

    it("records the rest of its session into a new recording", async () => {
      resumeAnswers(() => HttpResponse.json({ token: "resumed" }));
      const { ws } = await openTerminal({ ...restored, record: true });
      const recorder = new FakeRecorder();

      attach(ws, 0);
      output(ws, "kept output");
      recorderCreation.finish(recorder);

      await vi.waitFor(() => expect(recorder.sessionUid).toBe("kept-uid"));
      expect(recorder.recorded).toBe("kept output");
    });

    it("says the shell ended when the server no longer keeps it", async () => {
      resumeAnswers(() => HttpResponse.json(null, { status: 404 }));

      renderTerminal(restored);

      expect(await screen.findByRole("alert")).toHaveTextContent("Shell ended");
    });
  });
});

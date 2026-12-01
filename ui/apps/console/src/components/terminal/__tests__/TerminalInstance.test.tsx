import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { createTestWrapper } from "@/tests/wrapper";
import { mockNamespace, mockRecordingMeta } from "@/tests/factories";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { setEdition } from "@/tests/edition";
import { server } from "@/tests/msw";
import { defaultHandlers } from "@/tests/handlers";
import { useTerminalStore, type TerminalSession } from "@/stores/terminalStore";
import { useRecordingsStore } from "@/stores/recordingsStore";
import { WS_KIND } from "../terminalErrors";

const recorderCreation = vi.hoisted(() => ({
  created: Promise.resolve<unknown>(undefined),
  finish: (_: unknown) => {},
  count: 0,
}));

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

class FakeWebSocket {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSED = 3;
  static readonly opened: FakeWebSocket[] = [];
  static refused = false;
  readyState = FakeWebSocket.OPEN;
  binaryType = "";
  onopen: (() => Promise<void>) | null = null;
  onmessage: ((event: { data: string | ArrayBuffer }) => void) | null = null;
  onclose: (() => void) | null = null;
  onerror: (() => void) | null = null;
  readonly wire: unknown[] = [];
  readonly query: URLSearchParams;
  constructor(url: string) {
    this.query = new URL(url).searchParams;
    FakeWebSocket.opened.push(this);
    if (FakeWebSocket.refused) {
      setTimeout(() => {
        void this.onopen?.();
        receive(this, WS_KIND.ERROR, "failed to find the credentials");
        drop(this);
      }, 0);
    }
  }

  send(data: string) {
    if (this.readyState === FakeWebSocket.CONNECTING) {
      throw new DOMException("still connecting", "InvalidStateError");
    }
    this.wire.push(JSON.parse(data));
  }

  close() {
    this.wire.push("close");
  }
}

class FakeRecorder {
  sessionUid?: string;
  discarded = false;
  setSessionUid(uid: string) {
    this.sessionUid = uid;
  }

  start() {}
  recordOutput() {}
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
  vi.stubGlobal("WebSocket", FakeWebSocket);
  server.use(
    http.post("*/ws/ssh/session", () => HttpResponse.json({ token: "t" })),
  );
  const { unmount } = renderTerminal(overrides);
  const ws = await vi.waitUntil(() => FakeWebSocket.opened[0]);
  return { ws, unmount };
}

async function startRecording(ws: FakeWebSocket, sessionUid: string) {
  const opening = ws.onopen?.();
  ws.onmessage?.({
    data: JSON.stringify({ kind: WS_KIND.SESSION, data: sessionUid }),
  });
  recorderCreation.finish(new FakeRecorder());
  await opening;
}

async function expectRecordingNotice(sessionUid: string) {
  await vi.waitFor(() =>
    expect(useRecordingsStore.getState().notice?.sessionUid).toBe(sessionUid),
  );
}

function receive(ws: FakeWebSocket, kind: number, data: string) {
  ws.onmessage?.({ data: JSON.stringify({ kind, data }) });
}

async function openSession(ws: FakeWebSocket, sessionUid: string) {
  await ws.onopen?.();
  receive(ws, WS_KIND.SESSION, sessionUid);
}

function output(ws: FakeWebSocket, text: string) {
  ws.onmessage?.({ data: new TextEncoder().encode(text).buffer });
}

function drop(ws: FakeWebSocket) {
  ws.readyState = FakeWebSocket.CLOSED;
  ws.onclose?.();
}

function resumeAnswers(answer: () => Response) {
  const requests: unknown[] = [];
  server.use(
    http.post("*/ws/ssh/session/resume", async ({ request }) => {
      requests.push(await request.json());
      return answer();
    }),
  );
  return requests;
}

async function attached(resumed: FakeWebSocket, offset: number) {
  await resumed.onopen?.();
  receive(resumed, WS_KIND.OFFSET, String(offset));
}

async function droppedAndResumed(ws: FakeWebSocket) {
  resumeAnswers(() => HttpResponse.json({ token: "resumed" }));
  drop(ws);
  return vi.waitUntil(() => FakeWebSocket.opened[1]);
}

beforeEach(() => {
  server.use(
    ...defaultHandlers,
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(mockNamespace()),
    ),
  );
  seedAuthStore();
  setEdition("community");
  useTerminalStore.setState({ sessions: [makeSession()] });
  useRecordingsStore.setState({ notice: null });
  recorderCreation.count = 0;
  recorderCreation.created = new Promise((resolve) => {
    recorderCreation.finish = resolve;
  });
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  FakeWebSocket.opened.length = 0;
  FakeWebSocket.refused = false;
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

  it("keeps the session id on a recording that starts after the session does", async () => {
    const { ws, unmount } = await openTerminal({ record: true });

    await startRecording(ws, "session-uid");
    useTerminalStore.getState().close("session-1");
    unmount();

    await expectRecordingNotice("session-uid");
  });

  it("finishes the recording when the server ends the terminal with an error, before the socket closes", async () => {
    const { ws } = await openTerminal({ record: true });

    await startRecording(ws, "session-uid");
    ws.onmessage?.({
      data: JSON.stringify({
        kind: WS_KIND.ERROR,
        data: "failed to connect to device",
      }),
    });

    await expectRecordingNotice("session-uid");
  });

  it("tells the server the terminal was closed on purpose before closing its socket", async () => {
    const { ws, unmount } = await openTerminal();

    useTerminalStore.getState().close("session-1");
    unmount();

    expect(ws.wire).toEqual([{ kind: 8 }, "close"]);
  });

  it("closes the socket without telling the server when the terminal is still open", async () => {
    const { ws, unmount } = await openTerminal();

    unmount();

    expect(ws.wire).toEqual(["close"]);
  });

  it("closes a socket that is still connecting without telling the server", async () => {
    const { ws, unmount } = await openTerminal();
    ws.readyState = FakeWebSocket.CONNECTING;

    useTerminalStore.getState().close("session-1");
    unmount();

    expect(ws.wire).toEqual(["close"]);
  });

  it("asks the server to keep its terminal after a drop, so it can resume it", async () => {
    const requests: unknown[] = [];
    vi.stubGlobal("WebSocket", FakeWebSocket);
    server.use(
      http.post("*/ws/ssh/session", async ({ request }) => {
        requests.push(await request.json());
        return HttpResponse.json({ token: "t" });
      }),
    );

    renderTerminal();
    await vi.waitUntil(() => FakeWebSocket.opened[0]);

    expect(requests).toEqual([expect.objectContaining({ resumable: true })]);
  });

  it("resumes a dropped terminal from the output it already received", async () => {
    const { ws } = await openTerminal();
    const requests = resumeAnswers(() => HttpResponse.json({ token: "resumed" }));
    await openSession(ws, "session-uid");
    output(ws, "héllo");

    drop(ws);
    const resumed = await vi.waitUntil(() => FakeWebSocket.opened[1]);

    expect(requests).toEqual([{ session: "session-uid" }]);
    expect(resumed.query.get("token")).toBe("resumed");
    expect(resumed.query.get("offset")).toBe("6");
  });

  it("shows the terminal is reconnecting until the server reattaches it", async () => {
    const { ws } = await openTerminal();
    await openSession(ws, "session-uid");

    const resumed = await droppedAndResumed(ws);

    expect(await screen.findByRole("status")).toHaveTextContent(
      "Reconnecting…",
    );
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await resumed.onopen?.();
    expect(useTerminalStore.getState().sessions[0].connectionStatus).toBe(
      "connecting",
    );
    receive(resumed, WS_KIND.OFFSET, "0");
    await vi.waitFor(() =>
      expect(screen.queryByRole("status")).not.toBeInTheDocument(),
    );
    expect(useTerminalStore.getState().sessions[0].connectionStatus).toBe(
      "connected",
    );
  });

  it.each([404, 401])(
    "ends the terminal when the server answers the resume with %i",
    async (status) => {
      const { ws } = await openTerminal();
      await openSession(ws, "session-uid");
      resumeAnswers(() => HttpResponse.json(null, { status }));

      drop(ws);

      expect(await screen.findByRole("alert")).toHaveTextContent(
        "The session has ended.",
      );
    },
  );

  it("ends the terminal when it is gone by the time the resumed socket opens", async () => {
    const { ws } = await openTerminal();
    await openSession(ws, "session-uid");
    const resumed = await droppedAndResumed(ws);

    receive(resumed, WS_KIND.ERROR, "failed to find the terminal");
    drop(resumed);

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "The session has ended.",
    );
    expect(FakeWebSocket.opened).toHaveLength(2);
  });

  it("stops and offers to open it again when another tab takes its session", async () => {
    const { ws } = await openTerminal();
    await openSession(ws, "session-uid");
    const resumed = await droppedAndResumed(ws);
    await attached(resumed, 0);

    receive(resumed, WS_KIND.ERROR, "the terminal was opened somewhere else");
    drop(resumed);

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "This terminal was opened in another tab or window.",
    );
    expect(screen.getByRole("button", { name: "Retry" })).toBeInTheDocument();
    expect(FakeWebSocket.opened).toHaveLength(2);
  });

  it("asks to switch back to the device's namespace while the resume is refused, and resumes once it is not", async () => {
    const { ws } = await openTerminal();
    await openSession(ws, "session-uid");
    let refused = true;
    resumeAnswers(() =>
      refused
        ? HttpResponse.json(null, { status: 403 })
        : HttpResponse.json({ token: "resumed" }),
    );

    drop(ws);

    await vi.waitFor(() =>
      expect(screen.getByRole("status")).toHaveTextContent(
        "Switch back to this device's namespace to resume.",
      ),
    );
    refused = false;
    const resumed = await vi.waitUntil(() => FakeWebSocket.opened[1], {
      timeout: 3000,
    });
    expect(resumed.query.get("token")).toBe("resumed");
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

  it("backs off and gives up while the server refuses every resumed socket", async () => {
    const { ws } = await openTerminal();
    await openSession(ws, "session-uid");
    resumeAnswers(() => HttpResponse.json({ token: "resumed" }));
    vi.useFakeTimers({ toFake: ["setTimeout", "Date"] });
    FakeWebSocket.refused = true;

    drop(ws);
    await vi.advanceTimersByTimeAsync(60_000);
    const openedInTheFirstMinute = FakeWebSocket.opened.length;
    await vi.advanceTimersByTimeAsync(10 * 60_000);

    vi.useRealTimers();
    expect(openedInTheFirstMinute).toBeLessThan(10);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Could not reconnect to the terminal.",
    );
  });

  it("resumes a later drop at once, however long after the last one", async () => {
    const { ws } = await openTerminal();
    await openSession(ws, "session-uid");
    vi.useFakeTimers({ toFake: ["Date"] });
    const resumed = await droppedAndResumed(ws);
    await attached(resumed, 0);

    vi.setSystemTime(Date.now() + 10 * 60_000);
    drop(resumed);

    await vi.waitUntil(() => FakeWebSocket.opened[2], { timeout: 500 });
  });

  it("keeps trying while the server may still keep the terminal, then offers a new session", async () => {
    const { ws } = await openTerminal();
    await openSession(ws, "session-uid");
    const requests = resumeAnswers(() => HttpResponse.error());
    server.use(http.get("*/info", () => HttpResponse.error()));
    vi.useFakeTimers({ toFake: ["setTimeout", "Date"] });

    drop(ws);
    await vi.advanceTimersByTimeAsync(60_000);
    expect(requests.length).toBeGreaterThan(3);
    await vi.advanceTimersByTimeAsync(4 * 60_000 + 20_000);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await vi.advanceTimersByTimeAsync(5 * 60_000);
    vi.useRealTimers();

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Could not reconnect to the terminal.",
    );
    expect(screen.getByRole("button", { name: "Retry" })).toBeInTheDocument();
    expect(FakeWebSocket.opened).toHaveLength(1);
  });

  it("counts on from where the server says a replay starts", async () => {
    const { ws } = await openTerminal();
    await openSession(ws, "session-uid");
    output(ws, "abc");
    const resumed = await droppedAndResumed(ws);
    await resumed.onopen?.();
    const requests = resumeAnswers(() => HttpResponse.json({ token: "again" }));

    receive(resumed, WS_KIND.OFFSET, "200000");
    output(resumed, "de");
    drop(resumed);

    const again = await vi.waitUntil(() => FakeWebSocket.opened[2]);
    expect(requests).toEqual([{ session: "session-uid" }]);
    expect(again.query.get("offset")).toBe("200002");
  });

  it("asks for a new resume token when the last one expired before its socket opened", async () => {
    const { ws } = await openTerminal();
    await openSession(ws, "session-uid");
    const resumed = await droppedAndResumed(ws);
    const requests = resumeAnswers(() => HttpResponse.json({ token: "again" }));

    receive(resumed, WS_KIND.ERROR, "failed to find the credentials");
    drop(resumed);

    const again = await vi.waitUntil(() => FakeWebSocket.opened[2], {
      timeout: 3000,
    });
    expect(requests).toEqual([{ session: "session-uid" }]);
    expect(again.query.get("token")).toBe("again");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("ends a terminal that drops before its session starts, without resuming", async () => {
    const { ws } = await openTerminal();
    const requests = resumeAnswers(() => HttpResponse.json({ token: "r" }));
    await ws.onopen?.();

    drop(ws);

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "The session has ended.",
    );
    expect(requests).toEqual([]);
  });

  it("keeps recording across a reconnect", async () => {
    const { ws } = await openTerminal({ record: true });
    await startRecording(ws, "session-uid");

    const resumed = await droppedAndResumed(ws);
    await attached(resumed, 0);

    expect(useRecordingsStore.getState().notice).toBeNull();
    expect(recorderCreation.count).toBe(1);
    receive(resumed, WS_KIND.ERROR, "failed to find the terminal");
    await expectRecordingNotice("session-uid");
  });

  it("discards a recording that starts after the terminal ended", async () => {
    const { ws } = await openTerminal({ record: true });
    const recorder = new FakeRecorder();

    const opening = ws.onopen?.();
    receive(ws, WS_KIND.ERROR, "failed to connect to device");
    recorderCreation.finish(recorder);
    await opening;

    expect(recorder.discarded).toBe(true);
  });
});

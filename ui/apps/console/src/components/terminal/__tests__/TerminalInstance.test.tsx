import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { createTestWrapper } from "@/tests/wrapper";
import { mockNamespace, mockRecordingMeta } from "@/tests/factories";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { server } from "@/tests/msw";
import { defaultHandlers } from "@/tests/handlers";
import { useTerminalStore, type TerminalSession } from "@/stores/terminalStore";
import { useRecordingsStore } from "@/stores/recordingsStore";
import { WS_KIND } from "../terminalErrors";

const recorderCreation = vi.hoisted(() => ({
  created: Promise.resolve<unknown>(undefined),
  finish: (_: unknown) => {},
}));

vi.mock("@/utils/recordings", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/utils/recordings")>()),
  OpfsCastRecorder: { create: () => recorderCreation.created },
  listRecordings: vi.fn(async () => []),
}));

class FakeWebSocket {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly opened: FakeWebSocket[] = [];
  readyState = FakeWebSocket.OPEN;
  binaryType = "";
  onopen: (() => Promise<void>) | null = null;
  onmessage: ((event: { data: string }) => void) | null = null;
  onclose: (() => void) | null = null;
  onerror: (() => void) | null = null;
  readonly wire: unknown[] = [];
  constructor() {
    FakeWebSocket.opened.push(this);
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
  setSessionUid(uid: string) {
    this.sessionUid = uid;
  }

  start() {}
  recordOutput() {}
  recordResize() {}
  async discard() {}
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

beforeEach(() => {
  server.use(
    ...defaultHandlers,
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(mockNamespace()),
    ),
  );
  seedAuthStore();
  useTerminalStore.setState({ sessions: [makeSession()] });
  useRecordingsStore.setState({ notice: null });
  recorderCreation.created = new Promise((resolve) => {
    recorderCreation.finish = resolve;
  });
});

afterEach(() => {
  vi.unstubAllGlobals();
  FakeWebSocket.opened.length = 0;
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
    const { ws } = await openTerminal({ record: true });

    await startRecording(ws, "session-uid");
    ws.onclose?.();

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
});

import { renderHook, act } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { mockDevice, mockRecordingMeta, mockSession } from "@/tests/factories";
import { server } from "@/tests/msw";

const readRecording = vi.hoisted(() => vi.fn<() => Promise<string>>());

// eslint-disable-next-line conventions/no-own-module-mock -- jsdom has no Origin Private File System, the recordings store
vi.mock("@/utils/recordings", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/utils/recordings")>()),
  readRecording,
}));

const { useRecordingsStore } = await import("@/stores/recordingsStore");
const { useTerminalStore } = await import("@/stores/terminalStore");
const { useSessionRecording } = await import("../useSessionRecording");

const session = mockSession({ uid: "session-1" });

function serveRecording(body: string) {
  let requests = 0;
  server.use(
    http.get("*/api/sessions/:uid/records/:seat", ({ params }) => {
      requests++;
      return params.seat === "0"
        ? HttpResponse.text(body)
        : HttpResponse.json({}, { status: 404 });
    }),
  );
  return () => requests;
}

function serveNoRecording() {
  server.use(
    http.get("*/api/sessions/:uid/records/:seat", () =>
      HttpResponse.json({}, { status: 404 }),
    ),
  );
}

function holdInBrowser(logs: string) {
  useRecordingsStore.setState({ recordings: [mockRecordingMeta()] });
  readRecording.mockResolvedValue(logs);
}

const { createObjectURL, revokeObjectURL } = URL;

function captureDownloads() {
  const saved: { blob?: Blob; filename?: string } = {};
  URL.createObjectURL = (blob: Blob) => {
    saved.blob = blob;
    return "blob:recording";
  };
  URL.revokeObjectURL = () => {};
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
    this: HTMLAnchorElement,
  ) {
    saved.filename = this.download;
  });
  return saved;
}

async function play(result: {
  current: ReturnType<typeof useSessionRecording>;
}) {
  let played!: boolean;
  await act(async () => {
    played = await result.current.play(session);
  });
  return played;
}

const openRecordings = () =>
  useTerminalStore.getState().recordings.map((r) => [r.id, r.logs, r.shown]);

beforeEach(() => {
  useTerminalStore.setState({ sessions: [], recordings: [] });
  useRecordingsStore.setState({ recordings: [] });
  readRecording.mockReset();
});

afterEach(() => {
  vi.restoreAllMocks();
  URL.createObjectURL = createObjectURL;
  URL.revokeObjectURL = revokeObjectURL;
});

function serveSeats(bodies: Record<string, string>) {
  server.use(
    http.get("*/api/sessions/:uid/records/:seat", ({ params }) => {
      const body = bodies[String(params.seat)];
      return body === undefined
        ? HttpResponse.json({}, { status: 404 })
        : HttpResponse.text(body);
    }),
  );
}

describe("useSessionRecording", () => {
  it("opens the recording of seat 0 in its own tab", async () => {
    serveRecording("asciicast");
    const { result } = renderHook(() => useSessionRecording());

    expect(await play(result)).toBe(true);

    expect(openRecordings()).toEqual([["session-1", "asciicast", true]]);
  });

  it("brings an open recording forward without fetching it again", async () => {
    const requests = serveRecording("asciicast");
    const { result } = renderHook(() => useSessionRecording());
    await play(result);
    useTerminalStore.getState().minimizeAll();

    await play(result);

    expect(requests()).toBe(1);
    expect(openRecordings()).toEqual([["session-1", "asciicast", true]]);
  });

  it("plays the copy the browser holds instead of fetching one", async () => {
    const requests = serveRecording("from-server");
    holdInBrowser("from-browser");
    const { result } = renderHook(() => useSessionRecording());

    await play(result);

    expect(requests()).toBe(0);
    expect(openRecordings()).toEqual([["session-1", "from-browser", true]]);
  });

  it("says so, and opens nothing, when the recording cannot be read", async () => {
    serveNoRecording();
    const { result } = renderHook(() => useSessionRecording());

    const played = await play(result);

    expect(played).toBe(false);
    expect(result.current.error).toBe("Failed to load recording");
    expect(openRecordings()).toEqual([]);
  });

  it("clears the error once a recording plays", async () => {
    serveNoRecording();
    const { result } = renderHook(() => useSessionRecording());
    await play(result);
    serveRecording("asciicast");

    await play(result);

    expect(result.current.error).toBeNull();
  });

  it("clears an earlier error when it brings an open recording forward", async () => {
    serveRecording("asciicast");
    const { result } = renderHook(() => useSessionRecording());
    await play(result);
    serveNoRecording();
    await act(() => result.current.download(session));
    expect(result.current.error).toBe("Failed to download recording");

    await play(result);

    expect(result.current.error).toBeNull();
  });

  it("tells whose recording failed when an earlier play fails after a later download", async () => {
    let failPlay!: () => void;
    const playGate = new Promise<void>((resolve) => (failPlay = resolve));
    server.use(
      http.get("*/api/sessions/:uid/records/:seat", async ({ params }) => {
        if (params.seat === "0") return HttpResponse.text("asciicast");
        await playGate;
        return HttpResponse.json({}, { status: 500 });
      }),
    );
    captureDownloads();
    const { result } = renderHook(() => useSessionRecording());

    let playing!: Promise<boolean>;
    act(() => {
      playing = result.current.play(session, 1);
    });
    await act(() => result.current.download(session, 0));
    await act(async () => {
      failPlay();
      await playing;
    });

    expect(result.current.error).toBe("Failed to load recording");
    expect(result.current.failedRecording).toBe("session-1#1");
  });

  it("saves the recording as a .cast named after the device and start time", async () => {
    serveRecording("asciicast");
    const saved = captureDownloads();
    const { result } = renderHook(() => useSessionRecording());

    await act(() =>
      result.current.download(
        mockSession({
          uid: "session-1",
          device: mockDevice({ name: "Web 01" }),
          started_at: "2024-01-01T00:00:00Z",
        }),
      ),
    );

    expect(saved.filename).toBe("shellhub-web-01-20240101-000000.cast");
    expect(await saved.blob?.text()).toBe("asciicast");
    expect(result.current.error).toBeNull();
  });

  it("saves the copy the browser holds instead of fetching one", async () => {
    const requests = serveRecording("from-server");
    holdInBrowser("from-browser");
    const saved = captureDownloads();
    const { result } = renderHook(() => useSessionRecording());

    await act(() => result.current.download(session));

    expect(requests()).toBe(0);
    expect(await saved.blob?.text()).toBe("from-browser");
  });

  describe("while the session is still active", () => {
    const active = mockSession({
      uid: "session-1",
      active: true,
      recorded: true,
    });
    const stillActive =
      "The session is still active. Its recording is available when it ends.";

    it("refuses to play it without fetching it", async () => {
      const requests = serveRecording("partial");
      const { result } = renderHook(() => useSessionRecording());

      let played!: boolean;
      await act(async () => {
        played = await result.current.play(active);
      });

      expect(played).toBe(false);
      expect(requests()).toBe(0);
      expect(result.current.error).toBe(stillActive);
      expect(openRecordings()).toEqual([]);
    });

    it("refuses to play the copy the browser holds", async () => {
      const requests = serveRecording("partial");
      holdInBrowser("partial");
      const { result } = renderHook(() => useSessionRecording());

      await act(() => result.current.play(active));

      expect(requests()).toBe(0);
      expect(readRecording).not.toHaveBeenCalled();
      expect(result.current.error).toBe(stillActive);
      expect(openRecordings()).toEqual([]);
    });

    it("refuses to download it", async () => {
      const requests = serveRecording("partial");
      holdInBrowser("partial");
      const saved = captureDownloads();
      const { result } = renderHook(() => useSessionRecording());

      await act(() => result.current.download(active));

      expect(requests()).toBe(0);
      expect(readRecording).not.toHaveBeenCalled();
      expect(saved.blob).toBeUndefined();
      expect(result.current.error).toBe(stillActive);
    });

    it("names the server's refusal when the listed session looked closed", async () => {
      server.use(
        http.get("*/api/sessions/:uid/records/:seat", () =>
          HttpResponse.json({}, { status: 409 }),
        ),
      );
      const { result } = renderHook(() => useSessionRecording());

      expect(await play(result)).toBe(false);
      expect(result.current.error).toBe(stillActive);
    });

    it("names the server's refusal of a download too", async () => {
      server.use(
        http.get("*/api/sessions/:uid/records/:seat", () =>
          HttpResponse.json({}, { status: 409 }),
        ),
      );
      const saved = captureDownloads();
      const { result } = renderHook(() => useSessionRecording());

      await act(() => result.current.download(session));

      expect(saved.blob).toBeUndefined();
      expect(result.current.error).toBe(stillActive);
    });
  });

  it("says so when the recording cannot be downloaded", async () => {
    serveNoRecording();
    const { result } = renderHook(() => useSessionRecording());

    await act(() => result.current.download(session));

    expect(result.current.error).toBe("Failed to download recording");
  });

  describe("per seat", () => {
    it("opens the seat it is asked for in a tab of its own", async () => {
      serveSeats({ 0: "first", 1: "second" });
      const { result } = renderHook(() => useSessionRecording());

      await act(async () => {
        await result.current.play(session, 0);
        await result.current.play(session, 1);
      });

      expect(
        useTerminalStore
          .getState()
          .recordings.map((r) => [r.id, r.sessionUid, r.seat, r.logs]),
      ).toEqual([
        ["session-1", "session-1", 0, "first"],
        ["session-1#1", "session-1", 1, "second"],
      ]);
    });

    it("fetches another seat from the server even when the browser holds seat zero's copy", async () => {
      serveSeats({ 1: "from-server" });
      holdInBrowser("from-browser");
      const { result } = renderHook(() => useSessionRecording());

      await act(async () => {
        await result.current.play(session, 1);
      });

      expect(openRecordings()).toEqual([["session-1#1", "from-server", true]]);
    });

    it("saves the seat it is asked for", async () => {
      serveSeats({ 0: "first", 1: "second" });
      const saved = captureDownloads();
      const { result } = renderHook(() => useSessionRecording());

      await act(() =>
        result.current.download(
          mockSession({
            uid: "session-1",
            device: mockDevice({ name: "Web 01" }),
            started_at: "2024-01-01T00:00:00Z",
          }),
          1,
        ),
      );

      expect(await saved.blob?.text()).toBe("second");
      expect(saved.filename).toBe(
        "shellhub-web-01-20240101-000000-seat-1.cast",
      );
    });

    it("marks a seat as deleted when the server has no recording for it", async () => {
      serveSeats({ 0: "first" });
      const { result } = renderHook(() => useSessionRecording());

      await act(async () => {
        await result.current.play(session, 1);
      });

      expect(result.current.deleted).toEqual(["session-1#1"]);
    });

    it("marks nothing as deleted when the server fails for another reason", async () => {
      server.use(
        http.get("*/api/sessions/:uid/records/:seat", () =>
          HttpResponse.json({}, { status: 500 }),
        ),
      );
      const { result } = renderHook(() => useSessionRecording());

      await act(async () => {
        await result.current.play(session, 1);
      });

      expect(result.current.deleted).toEqual([]);
    });
  });
});

import { Buffer } from "buffer";
import { http, HttpResponse } from "msw";
import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import type { TerminalSession } from "@/stores/terminalStore";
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
import { server } from "@/tests/msw";
import { RSA_PRIVATE_KEY } from "@/tests/sshKeyFixtures";
import { verifies } from "@/tests/sshSignatures";
import {
  CREDENTIALS_NOT_FOUND,
  openTerminalConnection,
  WS_KIND,
} from "./terminalConnection";

vi.mock("buffer", () => ({ Buffer: globalThis.Buffer }));

const SESSION_UID = "session-uid";

type Credentials = Partial<
  Pick<
    TerminalSession,
    "privateKey" | "passphrase" | "browserKey" | "sessionUid" | "container"
  >
>;

function connect(credentials: Credentials = {}) {
  const on = {
    output: vi.fn(),
    text: vi.fn(),
    status: vi.fn(),
    reconnecting: vi.fn(),
    session: vi.fn(),
    approval: vi.fn(),
    credentialsUsed: vi.fn(),
    end: vi.fn(),
  };
  const connection = openTerminalConnection(
    {
      deviceUid: "device-uid",
      username: "root",
      password: "secret",
      ...credentials,
    },
    () => ({ cols: 80, rows: 24 }),
    on,
  );
  return { on, connection };
}

async function opened(credentials: Credentials = {}) {
  const connected = connect(credentials);
  const ws = await vi.waitUntil(() => FakeWebSocket.opened[0]);
  return { ...connected, ws };
}

beforeEach(() => {
  vi.stubGlobal("WebSocket", FakeWebSocket);
  server.use(
    http.post("*/ws/ssh/session", () => HttpResponse.json({ token: "t" })),
  );
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  FakeWebSocket.reset();
});

describe("openTerminalConnection", () => {
  describe("starting a session", () => {
    it("opens the socket with the session's token and the terminal's size", async () => {
      const { ws } = await opened();

      expect(ws.query.get("token")).toBe("t");
      expect(ws.query.get("offset")).toBe("0");
      expect(ws.query.get("cols")).toBe("80");
      expect(ws.query.get("rows")).toBe("24");
    });

    it("asks the server to keep the terminal after a drop, so it can resume it", async () => {
      const requests: unknown[] = [];
      server.use(
        http.post("*/ws/ssh/session", async ({ request }) => {
          requests.push(await request.json());
          return HttpResponse.json({ token: "t" });
        }),
      );

      await opened();

      expect(requests).toEqual([expect.objectContaining({ resumable: true })]);
    });

    it.each([
      ["accessDenied", 403],
      ["limit", 409],
      ["startFailed", 500],
    ])(
      "ends as %s when the server answers the session request with %i",
      async (reason, status) => {
        server.use(
          http.post("*/ws/ssh/session", () =>
            HttpResponse.json(null, { status }),
          ),
        );
        const { on } = connect();

        await vi.waitFor(() => expect(on.end).toHaveBeenCalledWith({ reason }));
        expect(on.status).toHaveBeenLastCalledWith("disconnected");
        expect(FakeWebSocket.opened).toHaveLength(0);
      },
    );

    it("counts as connected once the socket opens", async () => {
      const { on, ws } = await opened();

      ws.onopen?.();

      expect(on.status).toHaveBeenLastCalledWith("connected");
    });
  });

  describe("reading frames", () => {
    it("passes terminal output on as bytes", async () => {
      const { on, ws } = await opened();

      output(ws, "hi");

      expect(on.output).toHaveBeenCalledOnce();
      expect(new TextDecoder().decode(on.output.mock.calls[0][0])).toBe("hi");
    });

    it.each([
      ["plain terminal output", "$ ls"],
      ["a JSON number", "5"],
      ["JSON null", "null"],
      ["a string kind", '{"kind":"4","data":"boom"}'],
      ["object data", '{"kind":2,"data":{"cols":80}}'],
      ["no kind", '{"data":"x"}'],
      ["no data", '{"kind":8}'],
    ])("writes a text frame of %s as text", async (_, frame) => {
      const { on, ws } = await opened();

      ws.onmessage?.({ data: frame });

      expect(on.text).toHaveBeenCalledWith(frame);
      expect(on.end).not.toHaveBeenCalled();
    });

    it("ends once with the error the server reports, ignoring the close that follows", async () => {
      const { on, ws } = await opened();
      startSession(ws, SESSION_UID);

      receive(ws, WS_KIND.ERROR, "failed to connect to device");
      drop(ws);

      expect(on.end).toHaveBeenCalledOnce();
      expect(on.end).toHaveBeenCalledWith({
        reason: "server",
        message: "failed to connect to device",
      });
      expect(FakeWebSocket.opened).toHaveLength(1);
    });

    it("ends a connection that drops before its session starts, without resuming", async () => {
      const { on, ws } = await opened();
      const requests = resumeAnswers(() => HttpResponse.json({ token: "r" }));
      ws.onopen?.();

      drop(ws);

      expect(on.end).toHaveBeenCalledWith({ reason: "closed" });
      expect(requests).toEqual([]);
    });

    it("ends as a network failure when the socket failed before it closed", async () => {
      const { on, ws } = await opened();

      ws.onerror?.();
      drop(ws);

      expect(on.end).toHaveBeenCalledWith({ reason: "network" });
    });

    it("passes on the session uid", async () => {
      const { on, ws } = await opened();

      startSession(ws, SESSION_UID);

      expect(on.session).toHaveBeenCalledWith(SESSION_UID);
    });

    it("passes on an approval request", async () => {
      const { on, ws } = await opened();

      receive(ws, WS_KIND.REAUTH, "code-1");

      expect(on.approval).toHaveBeenCalledWith("code-1");
    });
  });

  describe("sending", () => {
    it("sends the answer to an approval request", async () => {
      const { connection, ws } = await opened();

      connection.answerApproval("123456");

      expect(ws.wire).toEqual([{ kind: WS_KIND.REAUTH_DONE, data: "123456" }]);
    });

    it("sends resizes only once the terminal has output", async () => {
      const { connection, ws } = await opened();

      connection.resize(100, 30);
      output(ws, "$ ");
      connection.resize(120, 40);

      expect(ws.wire).toEqual([
        { kind: WS_KIND.RESIZE, data: { cols: 120, rows: 40 } },
      ]);
    });

    it("sends resizes once the challenge is signed, before any output", async () => {
      const pair = await crypto.subtle.generateKey({ name: "Ed25519" }, false, [
        "sign",
      ]);
      const { connection, ws } = await opened({ browserKey: pair.privateKey });

      connection.resize(100, 30);
      receive(
        ws,
        WS_KIND.SIGNATURE,
        Buffer.from("challenge").toString("base64"),
      );
      await vi.waitFor(() => expect(ws.wire).toHaveLength(1));
      connection.resize(120, 40);

      expect(ws.wire).toEqual([
        { kind: WS_KIND.SIGNATURE, data: expect.any(String) },
        { kind: WS_KIND.RESIZE, data: { cols: 120, rows: 40 } },
      ]);
    });
  });

  describe("signing", () => {
    it("signs the server's challenge with the browser key", async () => {
      const pair = await crypto.subtle.generateKey({ name: "Ed25519" }, false, [
        "sign",
        "verify",
      ]);
      const { on, ws } = await opened({ browserKey: pair.privateKey });
      const challenge = Buffer.from("challenge");

      receive(ws, WS_KIND.SIGNATURE, challenge.toString("base64"));

      await vi.waitFor(() => expect(ws.wire).toHaveLength(1));
      const [sent] = ws.wire as Array<{ kind: number; data: string }>;
      expect(sent.kind).toBe(WS_KIND.SIGNATURE);
      expect(
        await crypto.subtle.verify(
          { name: "Ed25519" },
          pair.publicKey,
          Buffer.from(sent.data, "base64"),
          challenge,
        ),
      ).toBe(true);
      expect(on.credentialsUsed).toHaveBeenCalledOnce();
    });

    it("signs an RSA challenge with the algorithm the server asks for", async () => {
      const { ws } = await opened({ privateKey: RSA_PRIVATE_KEY });
      const challenge = Buffer.from("challenge");

      receive(ws, WS_KIND.SIGNATURE, challenge.toString("base64"), {
        algorithm: "rsa-sha2-512",
      });

      await vi.waitFor(() => expect(ws.wire).toHaveLength(1));
      const [sent] = ws.wire as Array<{ kind: number; data: string }>;
      expect(
        await verifies(
          RSA_PRIVATE_KEY,
          { name: "RSASSA-PKCS1-v1_5", hash: "SHA-512" },
          Buffer.from(sent.data, "base64"),
          challenge,
        ),
      ).toBe(true);
    });

    it("lets go of the key when the terminal ends while it signs", async () => {
      const pair = await crypto.subtle.generateKey({ name: "Ed25519" }, false, [
        "sign",
        "verify",
      ]);
      const { on, ws } = await opened({ browserKey: pair.privateKey });

      receive(ws, WS_KIND.SIGNATURE, Buffer.from("x").toString("base64"));
      receive(ws, WS_KIND.ERROR, "failed to connect to device");

      await vi.waitFor(() => expect(on.credentialsUsed).toHaveBeenCalledOnce());
      expect(ws.wire).toEqual([]);
    });

    it("signs the server's challenge with the private key", async () => {
      const pair = await crypto.subtle.generateKey({ name: "Ed25519" }, true, [
        "sign",
        "verify",
      ]);
      const pkcs8 = Buffer.from(
        await crypto.subtle.exportKey("pkcs8", pair.privateKey),
      ).toString("base64");
      const { on, ws } = await opened({
        privateKey: `-----BEGIN PRIVATE KEY-----\n${pkcs8}\n-----END PRIVATE KEY-----`,
      });
      const challenge = Buffer.from("challenge");

      receive(ws, WS_KIND.SIGNATURE, challenge.toString("base64"));

      await vi.waitFor(() => expect(ws.wire).toHaveLength(1));
      const [sent] = ws.wire as Array<{ kind: number; data: string }>;
      expect(sent.kind).toBe(WS_KIND.SIGNATURE);
      expect(
        await crypto.subtle.verify(
          { name: "Ed25519" },
          pair.publicKey,
          Buffer.from(sent.data, "base64"),
          challenge,
        ),
      ).toBe(true);
      expect(on.credentialsUsed).toHaveBeenCalledOnce();
    });

    it("closes the socket and lets go of the key when the challenge cannot be signed", async () => {
      const { on, ws } = await opened({ privateKey: "not a key" });

      receive(ws, WS_KIND.SIGNATURE, Buffer.from("x").toString("base64"));

      await vi.waitFor(() => expect(ws.wire).toEqual(["close"]));
      expect(on.text).toHaveBeenCalledWith(
        expect.stringContaining("Failed to sign authentication challenge."),
      );
      expect(on.credentialsUsed).toHaveBeenCalledOnce();
    });
  });

  describe("closing", () => {
    it.each([
      [true, [{ kind: WS_KIND.CLOSE }, "close"]],
      [false, ["close"]],
    ])(
      "tells the server the terminal closed on purpose only when it did (%s)",
      async (onPurpose, wire) => {
        const { connection, ws } = await opened();

        connection.close(onPurpose);

        expect(ws.wire).toEqual(wire);
      },
    );

    it("closes a socket that is still connecting without telling the server", async () => {
      const { connection, ws } = await opened();
      ws.readyState = FakeWebSocket.CONNECTING;

      connection.close(true);

      expect(ws.wire).toEqual(["close"]);
    });

    it("ends the shell through the server when closed on purpose while resuming", async () => {
      const { connection, ws } = await opened();
      startSession(ws, SESSION_UID);
      resumeAnswers(() => HttpResponse.error());
      const ended: unknown[] = [];
      server.use(
        http.post("*/ws/ssh/session/end", async ({ request }) => {
          ended.push(await request.json());
          return new HttpResponse(null, { status: 204 });
        }),
      );
      drop(ws);

      connection.close(true);

      await vi.waitFor(() => expect(ended).toEqual([{ session: SESSION_UID }]));
    });

    it("leaves the shell to the browser that took it over when closed on purpose", async () => {
      const { connection: replaced, ws } = await opened();
      startSession(ws, SESSION_UID);
      const ended: unknown[] = [];
      server.use(
        http.post("*/ws/ssh/session/end", async ({ request }) => {
          ended.push(await request.json());
          return new HttpResponse(null, { status: 204 });
        }),
      );
      receive(ws, WS_KIND.ERROR, "the terminal was opened somewhere else");
      drop(ws);
      replaced.close(true);

      const { connection: dropped } = connect();
      const other = await vi.waitUntil(() => FakeWebSocket.opened[1]);
      startSession(other, "other-uid");
      resumeAnswers(() => HttpResponse.error());
      drop(other);
      dropped.close(true);

      await vi.waitFor(() => expect(ended).toEqual([{ session: "other-uid" }]));
    });

    it("neither resumes nor ends once closed", async () => {
      const { on, connection, ws } = await opened();
      startSession(ws, SESSION_UID);
      const requests = resumeAnswers(() => HttpResponse.json({ token: "r" }));

      connection.close(false);
      drop(ws);

      expect(on.end).not.toHaveBeenCalled();
      expect(requests).toEqual([]);
    });
  });

  describe("resuming", () => {
    it("resumes a dropped terminal from the output it already received", async () => {
      const { ws } = await opened();
      const requests = resumeAnswers(() =>
        HttpResponse.json({ token: "resumed" }),
      );
      startSession(ws, SESSION_UID);
      output(ws, "héllo");

      drop(ws);
      const resumed = await vi.waitUntil(() => FakeWebSocket.opened[1]);

      expect(requests).toEqual([{ session: SESSION_UID }]);
      expect(resumed.query.get("token")).toBe("resumed");
      expect(resumed.query.get("offset")).toBe("6");
    });

    it("is reconnecting until the server reattaches the terminal, not when the socket opens", async () => {
      const { on, ws } = await opened();
      startSession(ws, SESSION_UID);

      const resumed = await droppedAndResumed(ws);

      expect(on.reconnecting).toHaveBeenLastCalledWith("retrying");
      resumed.onopen?.();
      expect(on.status).toHaveBeenLastCalledWith("connecting");
      receive(resumed, WS_KIND.OFFSET, "0");
      expect(on.reconnecting).toHaveBeenLastCalledWith(null);
      expect(on.status).toHaveBeenLastCalledWith("connected");
      expect(on.end).not.toHaveBeenCalled();
    });

    it.each([
      ["ended", 404],
      ["closed", 401],
    ])(
      "ends as %s when the server answers the resume with %i",
      async (reason, status) => {
        const { on, ws } = await opened();
        startSession(ws, SESSION_UID);
        resumeAnswers(() => HttpResponse.json(null, { status }));

        drop(ws);

        await vi.waitFor(() => expect(on.end).toHaveBeenCalledWith({ reason }));
      },
    );

    it("ends when the terminal is gone by the time the resumed socket opens", async () => {
      const { on, ws } = await opened();
      startSession(ws, SESSION_UID);
      const resumed = await droppedAndResumed(ws);

      receive(resumed, WS_KIND.ERROR, "failed to find the terminal");
      drop(resumed);

      expect(on.end).toHaveBeenCalledWith({
        reason: "server",
        message: "failed to find the terminal",
      });
      expect(FakeWebSocket.opened).toHaveLength(2);
    });

    it("says the resume is refused by the device's namespace, and resumes once it is not", async () => {
      const { on, ws } = await opened();
      startSession(ws, SESSION_UID);
      let refused = true;
      resumeAnswers(() =>
        refused
          ? HttpResponse.json(null, { status: 403 })
          : HttpResponse.json({ token: "resumed" }),
      );

      drop(ws);

      await vi.waitFor(() =>
        expect(on.reconnecting).toHaveBeenLastCalledWith("otherNamespace"),
      );
      refused = false;
      const resumed = await vi.waitUntil(() => FakeWebSocket.opened[1], {
        timeout: 3000,
      });
      expect(resumed.query.get("token")).toBe("resumed");
    });

    it("asks for a new resume token when the last one expired before its socket opened", async () => {
      const { on, ws } = await opened();
      startSession(ws, SESSION_UID);
      const resumed = await droppedAndResumed(ws);
      const requests = resumeAnswers(() =>
        HttpResponse.json({ token: "again" }),
      );

      receive(resumed, WS_KIND.ERROR, CREDENTIALS_NOT_FOUND);
      drop(resumed);

      const again = await vi.waitUntil(() => FakeWebSocket.opened[2], {
        timeout: 3000,
      });
      expect(requests).toEqual([{ session: SESSION_UID }]);
      expect(again.query.get("token")).toBe("again");
      expect(on.end).not.toHaveBeenCalled();
    });

    it("counts on from where the server says a replay starts", async () => {
      const { ws } = await opened();
      startSession(ws, SESSION_UID);
      output(ws, "abc");
      const resumed = await droppedAndResumed(ws);
      resumed.onopen?.();
      const requests = resumeAnswers(() =>
        HttpResponse.json({ token: "again" }),
      );

      receive(resumed, WS_KIND.OFFSET, "200000");
      output(resumed, "de");
      drop(resumed);

      const again = await vi.waitUntil(() => FakeWebSocket.opened[2]);
      expect(requests).toEqual([{ session: SESSION_UID }]);
      expect(again.query.get("offset")).toBe("200002");
    });

    it("resumes a later drop at once, however long after the last one", async () => {
      const { ws } = await opened();
      startSession(ws, SESSION_UID);
      vi.useFakeTimers({ toFake: ["Date"] });
      const resumed = await droppedAndResumed(ws);
      attach(resumed, 0);

      vi.setSystemTime(Date.now() + 10 * 60_000);
      drop(resumed);

      await vi.waitUntil(() => FakeWebSocket.opened[2], { timeout: 500 });
    });

    it("backs off and keeps trying while the server refuses every resumed socket", async () => {
      const { on, ws } = await opened();
      startSession(ws, SESSION_UID);
      resumeAnswers(() => HttpResponse.json({ token: "resumed" }));
      vi.useFakeTimers({ toFake: ["setTimeout", "Date"] });
      FakeWebSocket.refused = true;

      drop(ws);
      await vi.advanceTimersByTimeAsync(60_000);
      const openedInTheFirstMinute = FakeWebSocket.opened.length;
      await vi.advanceTimersByTimeAsync(10 * 60_000);

      vi.useRealTimers();
      expect(openedInTheFirstMinute).toBeLessThan(10);
      const atLeastOneTryPerMinute = 10;
      expect(FakeWebSocket.opened.length).toBeGreaterThanOrEqual(
        openedInTheFirstMinute + atLeastOneTryPerMinute,
      );
      expect(on.end).not.toHaveBeenCalled();
    });

    it("keeps trying while the network is down, and attaches on the first try that gets through", async () => {
      const { on, ws } = await opened();
      startSession(ws, SESSION_UID);
      let networkDown = true;
      const requests = resumeAnswers(() =>
        networkDown
          ? HttpResponse.error()
          : HttpResponse.json({ token: "resumed" }),
      );
      vi.useFakeTimers({ toFake: ["setTimeout", "Date"] });

      drop(ws);
      await vi.advanceTimersByTimeAsync(60 * 60_000);
      expect(requests.length).toBeGreaterThan(100);
      expect(on.end).not.toHaveBeenCalled();

      networkDown = false;
      await vi.advanceTimersByTimeAsync(30_000);
      vi.useRealTimers();

      const resumed = await vi.waitUntil(() => FakeWebSocket.opened[1]);
      attach(resumed, 0);
      expect(on.status).toHaveBeenLastCalledWith("connected");
      expect(on.end).not.toHaveBeenCalled();
    });

    it("leaves the shell alone when it reattaches after a dropped socket", async () => {
      const { ws } = await opened();
      startSession(ws, SESSION_UID);
      const resumed = await droppedAndResumed(ws);

      attach(resumed, 0);

      expect(resumed.wire).toEqual([]);
    });
  });

  describe("restoring after a reload", () => {
    it("resumes the session from the start of what the server kept, without starting another", async () => {
      const starts: unknown[] = [];
      server.use(
        http.post("*/ws/ssh/session", () => {
          starts.push("start");
          return HttpResponse.json({ token: "t" });
        }),
      );
      const requests = resumeAnswers(() =>
        HttpResponse.json({ token: "resumed" }),
      );

      connect({ sessionUid: "kept-uid" });
      const resumed = await vi.waitUntil(() => FakeWebSocket.opened[0]);

      expect(requests).toEqual([{ session: "kept-uid" }]);
      expect(starts).toEqual([]);
      expect(resumed.query.get("token")).toBe("resumed");
      expect(resumed.query.get("offset")).toBe("0");
    });

    it("makes the shell redraw once the server reattaches it", async () => {
      resumeAnswers(() => HttpResponse.json({ token: "resumed" }));
      connect({ sessionUid: "kept-uid" });
      const resumed = await vi.waitUntil(() => FakeWebSocket.opened[0]);

      attach(resumed, 0);

      expect(resumed.wire).toEqual([
        { kind: WS_KIND.RESIZE, data: { cols: 79, rows: 24 } },
        { kind: WS_KIND.RESIZE, data: { cols: 80, rows: 24 } },
      ]);
    });

    it.each([
      ["ended", 404],
      ["closed", 401],
    ])("ends as %s when the server answers with %i", async (reason, status) => {
      resumeAnswers(() => HttpResponse.json(null, { status }));

      const { on } = connect({ sessionUid: "kept-uid" });

      await vi.waitFor(() => expect(on.end).toHaveBeenCalledWith({ reason }));
    });
  });
});

describe("a terminal in a container", () => {
  const container = { id: "aa", name: "shop-web-1" };
  const answer = (response: () => Response) =>
    server.use(
      http.post("*/api/devices/device-uid/containers/aa/terminal", response),
    );

  it("opens on the same socket as a device's, with the container's token", async () => {
    answer(() => HttpResponse.json({ token: "container-token" }));
    const { ws, on } = await opened({ container });
    startSession(ws, SESSION_UID);

    expect(ws.query.get("token")).toBe("container-token");
    expect(on.status).toHaveBeenLastCalledWith("connected");
  });

  it.each([
    { status: 428, end: { reason: "unregistered" } },
    { status: 403, end: { reason: "container", message: "Not yours." } },
  ])("says why it could not open on a $status", async ({ status, end }) => {
    answer(() => HttpResponse.json({ message: "not yours" }, { status }));
    const { on } = connect({ container });

    await vi.waitFor(() => expect(on.end).toHaveBeenCalledWith(end));
  });
});

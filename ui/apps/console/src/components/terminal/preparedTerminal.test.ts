import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { drop, FakeWebSocket, output, receive } from "@/tests/fakeWebSocket";
import { server } from "@/tests/msw";
import { prepareTerminal } from "./preparedTerminal";
import { openTerminalConnection, WS_KIND } from "./terminalConnection";

const CHALLENGE = "Y2hhbGxlbmdl";

const LOGIN = {
  deviceUid: "device-uid",
  username: "root",
};

async function login() {
  return {
    ...LOGIN,
    key: {
      privateKey: await browserKey(),
      fingerprint: "SHA256:key",
      publicKeyLine: "ssh-ed25519 AAAA",
    },
  };
}

async function prepared() {
  const terminal = prepareTerminal(await login());
  const ws = await vi.waitUntil(() => FakeWebSocket.opened[0]);
  return { terminal, ws };
}

async function browserKey() {
  const pair = await crypto.subtle.generateKey({ name: "Ed25519" }, false, [
    "sign",
    "verify",
  ]);
  return pair.privateKey;
}

function openWith(terminal: ReturnType<typeof prepareTerminal>) {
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
      deviceUid: LOGIN.deviceUid,
      username: LOGIN.username,
      password: "",
      fingerprint: terminal.key.fingerprint,
      publicKeyLine: terminal.key.publicKeyLine,
      browserKey: terminal.key.privateKey,
      prepared: terminal,
    },
    () => ({ cols: 132, rows: 43 }),
    on,
  );
  return { connection, on };
}

beforeEach(() => {
  vi.stubGlobal("WebSocket", FakeWebSocket);
  server.use(
    http.post("*/ws/ssh/session", () => HttpResponse.json({ token: "t" })),
  );
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  FakeWebSocket.reset();
});

describe("prepareTerminal", () => {
  it("holds the key challenge without answering it", async () => {
    const { terminal, ws } = await prepared();
    expect(terminal.asked()).toBe(false);

    receive(ws, WS_KIND.SIGNATURE, CHALLENGE);

    expect(terminal.asked()).toBe(true);
    expect(ws.wire).toEqual([]);
  });

  it("closes its socket when discarded", async () => {
    const { terminal, ws } = await prepared();

    terminal.discard();

    expect(ws.wire).toEqual(["close"]);
    expect(await terminal.claim()).toBeNull();
  });

  it("opens no socket when discarded before its token arrives", async () => {
    const terminal = prepareTerminal(await login());
    terminal.discard();

    expect(await terminal.claim()).toBeNull();
    expect(FakeWebSocket.opened).toHaveLength(0);
  });

  it("hands its socket over once", async () => {
    const { terminal, ws } = await prepared();
    receive(ws, WS_KIND.SIGNATURE, CHALLENGE);

    expect(await terminal.claim()).toMatchObject({
      challenge: { data: CHALLENGE },
    });
    expect(await terminal.claim()).toBeNull();
    terminal.discard();
    expect(ws.wire).toEqual([]);
  });
});

describe("opening a prepared terminal", () => {
  it("sizes it and answers the challenge on the socket already open", async () => {
    const { terminal, ws } = await prepared();
    receive(ws, WS_KIND.SIGNATURE, CHALLENGE);

    const { on } = openWith(terminal);
    await vi.waitFor(() => expect(ws.wire).toHaveLength(2));

    expect(ws.wire).toEqual([
      { kind: WS_KIND.RESIZE, data: { cols: 132, rows: 43 } },
      { kind: WS_KIND.SIGNATURE, data: expect.any(String) },
    ]);
    output(ws, "$ ");
    expect(on.output).toHaveBeenCalledOnce();
    expect(FakeWebSocket.opened).toHaveLength(1);
  });

  it("waits for a challenge still on its way", async () => {
    const { terminal, ws } = await prepared();
    openWith(terminal);

    receive(ws, WS_KIND.SIGNATURE, CHALLENGE);

    await vi.waitFor(() => expect(ws.wire).toHaveLength(2));
  });

  it.each([
    ["dropped", (ws: FakeWebSocket) => drop(ws)],
    [
      "was refused",
      (ws: FakeWebSocket) => receive(ws, WS_KIND.ERROR, "refused"),
    ],
  ])("starts a session as usual when it %s", async (_, fail) => {
    const { terminal, ws } = await prepared();
    fail(ws);

    openWith(terminal);

    const second = await vi.waitUntil(() => FakeWebSocket.opened[1]);
    expect(second.query.get("cols")).toBe("132");
  });

  it("starts a session as usual once it is too old to leave time for an approval", async () => {
    const { terminal, ws } = await prepared();
    receive(ws, WS_KIND.SIGNATURE, CHALLENGE);
    const now = Date.now();
    vi.spyOn(Date, "now").mockReturnValue(now + 90_000);

    openWith(terminal);

    await vi.waitUntil(() => FakeWebSocket.opened[1]);
    expect(ws.wire).toEqual(["close"]);
  });

  it("keeps it for the terminal React mounts again right after the first", async () => {
    const { terminal, ws } = await prepared();
    receive(ws, WS_KIND.SIGNATURE, CHALLENGE);

    openWith(terminal).connection.close(false);
    openWith(terminal);

    await vi.waitFor(() => expect(ws.wire).toHaveLength(2));
    expect(ws.wire).not.toContain("close");
    expect(FakeWebSocket.opened).toHaveLength(1);
  });

  it("closes the socket when the terminal closed while it waited", async () => {
    const { terminal, ws } = await prepared();
    const { connection } = openWith(terminal);
    connection.close(true);

    receive(ws, WS_KIND.SIGNATURE, CHALLENGE);

    await vi.waitFor(() => expect(ws.wire).toEqual(["close"]));
  });
});

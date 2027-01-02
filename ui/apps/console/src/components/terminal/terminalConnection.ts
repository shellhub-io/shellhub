import { Buffer } from "buffer";
import { isSdkError } from "@/api/errors";
import {
  createWebSshSession,
  endWebSshSession,
  openDeviceContainerTerminal,
  resumeWebSshSession,
  type CreateWebSshSessionData,
} from "@/client";
import {
  containerErrorMessage,
  isUnregistered,
} from "@/components/containers/containerErrors";
import type { ConnectionStatus, TerminalSession } from "@/stores/terminalStore";
import { ignoreFailure } from "@/utils/failure";
import { generateSignature } from "@/utils/sshKeys";

const MAX_RECONNECT_DELAY_MS = 30_000;
const MAX_INPUT_LENGTH = 4096;
const SIGN_FAILED =
  "\r\n\x1b[1;31mFailed to sign authentication challenge.\x1b[0m\r\n";

/**
 * The WebSocket frame kinds. The values match the messageKind iota in ssh/web/messages.go, so
 * reordering them there without changing them here silently misroutes every frame.
 */
export const WS_KIND = {
  INPUT: 1,
  RESIZE: 2,
  SIGNATURE: 3,
  ERROR: 4,
  SESSION: 5,
  REAUTH: 6,
  REAUTH_DONE: 7,
  CLOSE: 8,
  OFFSET: 9,
} as const;

/**
 * The error the bridge sends when it no longer holds the token a socket opened with: the token
 * expired before the socket opened, or was already spent. On a first socket the session never
 * started; on a resumed one the terminal may still be kept, so a new resume can reach it.
 */
export const CREDENTIALS_NOT_FOUND = "failed to find the credentials";

/**
 * Why a terminal connection ended. server carries the error the server sent. accessDenied,
 * limit and startFailed mean the session could not be started, limit because the account already
 * keeps as many terminals as the server allows; closed means it ended with no error, or the
 * server answered a resume with 401; ended means the server answered a resume with 404 because it
 * no longer keeps the session; and network means the socket failed before the session started. A
 * terminal in a container has more of its own: container carries why it could not open, as a sentence
 * for the person, unregistered means this browser's SSH key has to be registered first, stopped that
 * the container whose log it follows stopped, and interrupted that the log broke off first.
 */
export type TerminalEnd =
  | { reason: "server" | "container"; message: string }
  | {
      reason:
        | "accessDenied"
        | "limit"
        | "startFailed"
        | "closed"
        | "ended"
        | "unregistered"
        | "stopped"
        | "interrupted"
        | "network";
    };

/**
 * The ending for a refused request to open a container: unregistered when this browser's SSH key is not
 * registered, otherwise container with the sentence containerErrorMessage gives for error.
 */
export function containerFailure(error: unknown): TerminalEnd {
  return isUnregistered(error)
    ? { reason: "unregistered" }
    : { reason: "container", message: containerErrorMessage(error) };
}

/**
 * Whether a dropped terminal is being resumed: retrying while it is, otherNamespace while the
 * server refuses the resume because the active namespace is not the device's, null otherwise.
 */
export type Reconnecting = null | "retrying" | "otherNamespace";

/**
 * What a terminal connection reports. status is connecting while the session starts or a dropped
 * or restored terminal resumes, connected once the first socket opens or the server reattaches a
 * resumed one (its OFFSET frame, not the socket opening), and disconnected when it ends.
 * reconnecting changes with each resume try, a restored terminal's first try included, and goes
 * back to null on reattach or end. output is the shell's output, in
 * order and exactly once, resumes included; text is a text frame that is not a protocol message,
 * or a local notice, for the terminal to show but not to record. end fires at most once. Nothing
 * fires after end or close but credentialsUsed, which fires after every signing attempt, signed
 * or failed, even one that finishes after the connection stopped, so the stored key can go.
 */
export interface TerminalConnectionEvents {
  output: (bytes: Uint8Array) => void;
  text: (text: string) => void;
  status: (status: ConnectionStatus) => void;
  reconnecting: (state: Reconnecting) => void;
  session: (uid: string) => void;
  approval: (code: string) => void;
  credentialsUsed: () => void;
  end: (end: TerminalEnd) => void;
}

/**
 * A running terminal connection. input, resize and answerApproval are dropped while no socket is
 * open, and resize also until the terminal has output or the challenge is signed. close ends it
 * for good, without firing end. With onPurpose it tells the server, so the server ends the shell
 * at once instead of keeping it to resume: through the open socket, or through the end route
 * when the session started and no socket is open. Closed before the session started, or after it
 * ended, nothing is kept to end: an ended connection's shell is gone or belongs to the browser
 * that took it over. The end route is asked once and its answer is not awaited, so when that request
 * fails, as it does while the network is down, the server keeps the shell until it has been
 * detached for 24 hours, and it counts toward the account's terminals until then.
 */
export interface TerminalConnection {
  input: (data: string) => void;
  resize: (cols: number, rows: number) => void;
  answerApproval: (code: string) => void;
  close: (onPurpose: boolean) => void;
}

type Credentials = Pick<
  TerminalSession,
  | "deviceUid"
  | "username"
  | "password"
  | "fingerprint"
  | "publicKeyLine"
  | "privateKey"
  | "passphrase"
  | "browserKey"
  | "sessionUid"
  | "container"
>;

function parseMessage(
  data: string,
): { kind: number; data: string; algorithm?: string } | null {
  try {
    const msg: unknown = JSON.parse(data);
    if (
      typeof msg !== "object" ||
      msg === null ||
      !("kind" in msg) ||
      !("data" in msg) ||
      typeof msg.kind !== "number" ||
      typeof msg.data !== "string"
    ) {
      return null;
    }
    const algorithm =
      "algorithm" in msg && typeof msg.algorithm === "string"
        ? msg.algorithm
        : undefined;
    return { kind: msg.kind, data: msg.data, algorithm };
  } catch {
    return null;
  }
}

/**
 * Opens a web terminal on the device, or in one of its containers, and keeps it: it starts the session, answers the server's
 * key challenge, and resumes the terminal from the output already received when the socket
 * drops after the session started, backing off up to 30s between tries for as long as it is
 * open, until the server answers that it no longer keeps the terminal (404) or that the caller is
 * not signed in (401). Any other failure to resume, a 403 included, keeps it retrying. A start the
 * server refuses ends it at once, in a container as containerFailure says. size is read each time a
 * socket is created and when it redraws. Given a sessionUid, it starts no session and resumes that
 * one from the first output the server kept, as after a page reload, then resizes the terminal one
 * column narrower and back so full-screen programs redraw.
 */
export function openTerminalConnection(
  credentials: Credentials,
  size: () => { cols: number; rows: number },
  on: TerminalConnectionEvents,
): TerminalConnection {
  let closed = false;
  let ended = false;
  let ws: WebSocket | undefined;
  let sessionUid = credentials.sessionUid;
  let redraw = Boolean(sessionUid);
  let receivedBytes = 0;
  let resizeReady = false;
  let reconnecting: Reconnecting = null;
  let reconnectDelay = 0;
  let privateKey = credentials.privateKey;
  let passphrase = credentials.passphrase;

  const stopped = () => closed || ended;

  const send = (message: object) => {
    if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify(message));
  };

  function setReconnecting(state: Reconnecting) {
    reconnecting = state;
    on.reconnecting(state);
  }

  function end(reason: TerminalEnd) {
    if (stopped()) return;
    ended = true;
    setReconnecting(null);
    on.status("disconnected");
    on.end(reason);
  }

  function attach() {
    reconnectDelay = 0;
    setReconnecting(null);
    on.status("connected");
  }

  function forceRedraw() {
    const { cols, rows } = size();
    send({ kind: WS_KIND.RESIZE, data: { cols: cols - 1, rows } });
    send({ kind: WS_KIND.RESIZE, data: { cols, rows } });
  }

  async function sign(
    socket: WebSocket,
    challenge: string,
    algorithm?: string,
  ) {
    const key = credentials.browserKey ?? privateKey;
    if (!key) return;
    try {
      const bytes = Buffer.from(challenge, "base64");
      const signature =
        typeof key === "string"
          ? generateSignature(key, bytes, passphrase, algorithm)
          : Buffer.from(
              await crypto.subtle.sign({ name: "Ed25519" }, key, bytes),
            ).toString("base64");
      if (stopped()) return;
      socket.send(JSON.stringify({ kind: WS_KIND.SIGNATURE, data: signature }));
      resizeReady = true;
    } catch {
      if (stopped()) return;
      on.text(SIGN_FAILED);
      socket.close();
    } finally {
      privateKey = undefined;
      passphrase = undefined;
      on.credentialsUsed();
    }
  }

  function receive(
    socket: WebSocket,
    data: string | ArrayBuffer,
    resuming: boolean,
  ) {
    if (typeof data !== "string") {
      const bytes = new Uint8Array(data);
      receivedBytes += bytes.byteLength;
      resizeReady = true;
      on.output(bytes);
      return;
    }

    const msg = parseMessage(data);
    if (!msg) {
      on.text(data);
      return;
    }

    switch (msg.kind) {
      case WS_KIND.SIGNATURE:
        void sign(socket, msg.data, msg.algorithm);
        break;
      case WS_KIND.ERROR:
        if (resuming && msg.data === CREDENTIALS_NOT_FOUND) break;
        end({ reason: "server", message: msg.data });
        break;
      case WS_KIND.OFFSET:
        receivedBytes = Number(msg.data);
        attach();
        if (redraw) {
          redraw = false;
          forceRedraw();
        }
        break;
      case WS_KIND.SESSION:
        sessionUid = msg.data;
        on.session(msg.data);
        break;
      case WS_KIND.REAUTH:
        on.approval(msg.data);
        break;
      default:
        break;
    }
  }

  function openSocket(token: string, resuming: boolean) {
    const { cols, rows } = size();
    const proto = window.location.protocol === "https:" ? "wss:" : "ws:";
    const socket = new WebSocket(
      `${proto}//${window.location.host}/ws/ssh?token=${token}&offset=${receivedBytes}&cols=${cols}&rows=${rows}`,
    );
    socket.binaryType = "arraybuffer";
    ws = socket;
    let failed = false;

    socket.onopen = () => {
      if (!resuming && !stopped()) attach();
    };
    socket.onmessage = (event: MessageEvent<string | ArrayBuffer>) => {
      if (!stopped()) receive(socket, event.data, resuming);
    };
    socket.onclose = () => {
      if (stopped()) return;
      if (sessionUid) void reconnect(sessionUid);
      else end({ reason: failed ? "network" : "closed" });
    };
    socket.onerror = () => {
      failed = true;
    };
  }

  async function reconnect(uid: string) {
    setReconnecting(reconnecting ?? "retrying");
    on.status("connecting");
    for (;;) {
      await new Promise((resolve) => setTimeout(resolve, reconnectDelay));
      reconnectDelay = Math.min(
        Math.max(reconnectDelay * 2, 1000),
        MAX_RECONNECT_DELAY_MS,
      );
      if (stopped()) return;
      try {
        const { data } = await resumeWebSshSession({
          body: { session: uid },
          throwOnError: true,
        });
        if (!stopped()) openSocket(data.token, true);
        return;
      } catch (err) {
        if (stopped()) return;
        const status = isSdkError(err) ? err.status : undefined;
        if (status === 404 || status === 401) {
          end({ reason: status === 404 ? "ended" : "closed" });
          return;
        }
        setReconnecting(status === 403 ? "otherNamespace" : "retrying");
      }
    }
  }

  async function startInContainer(id: string) {
    try {
      const { data } = await openDeviceContainerTerminal({
        path: { uid: credentials.deviceUid, id },
        throwOnError: true,
      });
      if (!stopped()) openSocket(data.token, false);
    } catch (error) {
      end(containerFailure(error));
    }
  }

  async function start() {
    on.status("connecting");
    if (credentials.container) {
      await startInContainer(credentials.container.id);
      return;
    }
    const shared = {
      device: credentials.deviceUid,
      username: credentials.username,
      resumable: true,
    };
    const body: CreateWebSshSessionData["body"] = credentials.fingerprint
      ? {
          ...shared,
          fingerprint: credentials.fingerprint,
          public_key: credentials.publicKeyLine,
        }
      : { ...shared, password: credentials.password ?? "" };
    let token: string;
    try {
      ({ token } = (
        await createWebSshSession({ body, throwOnError: true })
      ).data);
    } catch (err) {
      const status = isSdkError(err) ? err.status : undefined;
      end({
        reason:
          status === 403
            ? "accessDenied"
            : status === 409
              ? "limit"
              : "startFailed",
      });
      return;
    }
    if (!stopped()) openSocket(token, false);
  }

  if (sessionUid) void reconnect(sessionUid);
  else void start();

  return {
    input: (data) =>
      send({ kind: WS_KIND.INPUT, data: data.slice(0, MAX_INPUT_LENGTH) }),
    resize: (cols, rows) => {
      if (resizeReady) send({ kind: WS_KIND.RESIZE, data: { cols, rows } });
    },
    answerApproval: (code) => send({ kind: WS_KIND.REAUTH_DONE, data: code }),
    close: (onPurpose) => {
      if (onPurpose && ws?.readyState === WebSocket.OPEN)
        send({ kind: WS_KIND.CLOSE });
      else if (onPurpose && sessionUid && !ended)
        void endWebSshSession({
          body: { session: sessionUid },
          throwOnError: true,
        }).catch(ignoreFailure);
      closed = true;
      ws?.close();
    },
  };
}

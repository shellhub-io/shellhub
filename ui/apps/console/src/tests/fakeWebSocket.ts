import { vi } from "vitest";
import { http, HttpResponse } from "msw";
import { server } from "@/tests/msw";
import {
  CREDENTIALS_NOT_FOUND,
  WS_KIND,
} from "@/components/terminal/terminalConnection";

/**
 * Stands in for the browser's WebSocket, stubbed in with vi.stubGlobal. Every socket opened is in
 * opened, in order, and a test drives it by calling its handlers. wire holds what the code under
 * test sent, parsed, and "close" where it closed the socket. A new socket starts OPEN, before
 * onopen is called, so a test can send on it without opening it first.
 */
export class FakeWebSocket {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSED = 3;
  static readonly opened: FakeWebSocket[] = [];
  static refused = false;
  readyState = FakeWebSocket.OPEN;
  binaryType = "";
  onopen: (() => void) | null = null;
  onmessage: ((event: { data: string | ArrayBuffer }) => void) | null = null;
  onclose: (() => void) | null = null;
  onerror: (() => void) | null = null;
  readonly wire: unknown[] = [];
  readonly query: URLSearchParams;
  /**
   * Records the socket in opened. While refused is set, the socket then opens, gets the error the
   * server sends for a spent token, and drops.
   */
  constructor(url: string) {
    this.query = new URL(url).searchParams;
    FakeWebSocket.opened.push(this);
    if (FakeWebSocket.refused) {
      setTimeout(() => {
        this.onopen?.();
        receive(this, WS_KIND.ERROR, CREDENTIALS_NOT_FOUND);
        drop(this);
      }, 0);
    }
  }

  /**
   * Records the message, parsed, in wire. Throws while connecting, as the browser's socket does.
   */
  send(data: string) {
    if (this.readyState === FakeWebSocket.CONNECTING) {
      throw new DOMException("still connecting", "InvalidStateError");
    }
    this.wire.push(JSON.parse(data));
  }

  /**
   * Records "close" in wire. It does not fire onclose; drop does that.
   */
  close() {
    this.wire.push("close");
  }

  /**
   * Forgets every socket opened and stops refusing. Call it after each test.
   */
  static reset() {
    FakeWebSocket.opened.length = 0;
    FakeWebSocket.refused = false;
  }
}

/**
 * Delivers a protocol message to the socket, as the server sends one, with any extra fields
 * the message carries, such as a signature request's algorithm.
 */
export function receive(
  ws: FakeWebSocket,
  kind: number,
  data: string,
  fields: Record<string, unknown> = {},
) {
  ws.onmessage?.({ data: JSON.stringify({ kind, data, ...fields }) });
}

/**
 * Delivers terminal output to the socket as a binary frame of its UTF-8 bytes.
 */
export function output(ws: FakeWebSocket, text: string) {
  ws.onmessage?.({ data: new TextEncoder().encode(text).buffer });
}

/**
 * Closes the socket from the far end, as a dropped connection does.
 */
export function drop(ws: FakeWebSocket) {
  ws.readyState = FakeWebSocket.CLOSED;
  ws.onclose?.();
}

/**
 * Opens the socket and starts the session on it with sessionUid, as the server does once the
 * shell is up.
 */
export function startSession(ws: FakeWebSocket, sessionUid: string) {
  ws.onopen?.();
  receive(ws, WS_KIND.SESSION, sessionUid);
}

/**
 * Opens a resumed socket and tells it where the replay starts, as the server does once it has
 * reattached the terminal.
 */
export function attach(ws: FakeWebSocket, offset: number) {
  ws.onopen?.();
  receive(ws, WS_KIND.OFFSET, String(offset));
}

/**
 * Answers every resume request with answer, and returns the bodies of the requests made.
 */
export function resumeAnswers(answer: () => Response) {
  const requests: unknown[] = [];
  server.use(
    http.post("*/ws/ssh/session/resume", async ({ request }) => {
      requests.push(await request.json());
      return answer();
    }),
  );
  return requests;
}

/**
 * Drops the socket and waits for the socket the resume opens. It answers every resume request
 * with the token "resumed", replacing any earlier resumeAnswers, and returns the second socket
 * opened, so ws must be the first.
 */
export async function droppedAndResumed(ws: FakeWebSocket) {
  resumeAnswers(() => HttpResponse.json({ token: "resumed" }));
  drop(ws);
  return vi.waitUntil(() => FakeWebSocket.opened[1]);
}

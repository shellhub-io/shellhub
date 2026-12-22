import { createWebSshSession } from "@/client";
import type { BrowserKey } from "@/utils/browserKey";
import {
  parseMessage,
  terminalSocket,
  WS_KIND,
  type SignatureChallenge,
} from "./terminalConnection";

const FRESH_MS = 80_000;

/**
 * A web terminal taken as far as the server's key challenge and held there, so that opening it
 * takes only the signature. Nobody is logged in and the server records no session until then.
 * asked says whether the challenge has arrived, which the server sends only for a key it knows, and
 * is under 80 seconds old: an older one leaves too little of the server's login time to answer an
 * approval. claim hands the socket over once the challenge is in, or null when it is too old or the
 * attempt ended before an answer, and works once: a later claim gets null. discard closes the
 * socket, and does nothing after a claim. The server drops an unanswered one after three minutes.
 */
export interface PreparedTerminal {
  key: BrowserKey;
  asked: () => boolean;
  claim: () => Promise<ClaimedTerminal | null>;
  discard: () => void;
}

/**
 * The open socket of a prepared terminal and the challenge that waits for its signature.
 */
export interface ClaimedTerminal {
  socket: WebSocket;
  challenge: SignatureChallenge;
}

/**
 * Starts reaching the device as username with an enrolled key, and returns at once.
 */
export function prepareTerminal(login: {
  deviceUid: string;
  username: string;
  key: BrowserKey;
}): PreparedTerminal {
  let socket: WebSocket | undefined;
  let discarded = false;
  let claimed = false;
  let waiting: ClaimedTerminal | undefined;
  const startedAt = Date.now();
  const fresh = () => Date.now() - startedAt < FRESH_MS;

  async function reach(): Promise<ClaimedTerminal | null> {
    const { data } = await createWebSshSession({
      body: {
        device: login.deviceUid,
        username: login.username,
        fingerprint: login.key.fingerprint,
        public_key: login.key.publicKeyLine,
        resumable: true,
      },
      throwOnError: true,
    });
    if (discarded) return null;

    const opened = terminalSocket(data.token, { cols: 80, rows: 24 });
    socket = opened;

    return new Promise((resolve) => {
      opened.onclose = () => {
        waiting = undefined;
        resolve(null);
      };
      opened.onmessage = (event: MessageEvent<string | ArrayBuffer>) => {
        const message =
          typeof event.data === "string" ? parseMessage(event.data) : null;
        if (message?.kind !== WS_KIND.SIGNATURE) {
          opened.close();
          resolve(null);
          return;
        }
        waiting = { socket: opened, challenge: message };
        resolve(waiting);
      };
    });
  }

  const reached = reach().catch(() => null);

  const asked = () => Boolean(waiting) && fresh();

  return {
    key: login.key,
    asked,
    claim: async () => {
      if (claimed || discarded) return null;
      claimed = true;
      const terminal = await reached;
      if (terminal?.socket.readyState === WebSocket.OPEN && fresh())
        return terminal;
      terminal?.socket.close();
      return null;
    },
    discard: () => {
      if (claimed) return;
      discarded = true;
      socket?.close();
    },
  };
}

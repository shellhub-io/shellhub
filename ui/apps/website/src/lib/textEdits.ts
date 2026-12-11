import {
  existsSync,
  readFileSync,
  renameSync,
  statSync,
  unwatchFile,
  watchFile,
  writeFileSync,
} from "node:fs";
import type { IncomingMessage, ServerResponse } from "node:http";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import type { AstroIntegration } from "astro";
import type { ViteDevServer, WebSocketClient } from "vite";
import {
  TEXT_EDITS_ENDPOINT,
  TextEditsEvent,
  type Reply,
} from "./textEditsProtocol";
import {
  InvalidRequest,
  parseBatch,
  parseChoice,
  sourceOf,
  trustedRequest,
  type Batch,
} from "./textEditsServer";

const FILE = ".text-edits.json";
const LISTENING_FILE = ".text-edits.listening";
const REPLIES_FILE = ".text-edits.replies.json";
const LISTENING_MAX_AGE_MS = 15_000;
const LISTENING_CHECK_MS = 2000;
const MAX_BODY_BYTES = 1024 * 1024;

function readJsonList<T>(path: string): T[] {
  if (!existsSync(path)) return [];
  try {
    const parsed: unknown = JSON.parse(readFileSync(path, "utf8"));
    return Array.isArray(parsed) ? (parsed as T[]) : [];
  } catch {
    return [];
  }
}

function readBatchesToAppend(
  path: string,
  warn: (msg: string) => void,
): Batch[] {
  if (!existsSync(path)) return [];
  const content = readFileSync(path, "utf8");
  if (content.trim() === "") return [];
  let parsed: unknown;
  try {
    parsed = JSON.parse(content);
  } catch {
    parsed = undefined;
  }
  if (Array.isArray(parsed)) return parsed as Batch[];
  const copy = `${path.replace(/\.json$/, "")}.unreadable-${Date.now()}.json`;
  renameSync(path, copy);
  warn(`text edits: ${path} was not a JSON list; kept it as ${copy}`);
  return [];
}

function appendBatch(
  path: string,
  batch: Omit<Batch, "sentAt">,
  warn: (msg: string) => void,
): void {
  const batches = readBatchesToAppend(path, warn);
  batches.push({ ...batch, sentAt: new Date().toISOString() });
  writeFileSync(path, `${JSON.stringify(batches, null, 2)}\n`);
}

function listening(root: string): boolean {
  const stat = statSync(join(root, LISTENING_FILE), { throwIfNoEntry: false });
  return stat !== undefined && Date.now() - stat.mtimeMs < LISTENING_MAX_AGE_MS;
}

function readBody(req: IncomingMessage): Promise<string> {
  return new Promise((resolve, reject) => {
    let size = 0;
    const chunks: Buffer[] = [];
    req.on("data", (chunk: Buffer) => {
      size += chunk.length;
      if (size <= MAX_BODY_BYTES) chunks.push(chunk);
    });
    req.on("end", () => {
      if (size > MAX_BODY_BYTES) {
        reject(new InvalidRequest("body over 1 MiB"));
        return;
      }
      resolve(Buffer.concat(chunks).toString("utf8"));
    });
    req.on("error", reject);
  });
}

function openChannel(root: string, server: ViteDevServer): void {
  let last = listening(root);
  const repliesFile = join(root, REPLIES_FILE);
  const poll = setInterval(() => {
    const now = listening(root);
    if (now === last) return;
    last = now;
    server.ws.send(TextEditsEvent.listening, { listening: now });
  }, LISTENING_CHECK_MS);
  poll.unref();
  server.httpServer?.once("close", () => {
    clearInterval(poll);
    unwatchFile(repliesFile);
  });
  watchFile(repliesFile, { interval: 1000 }, () => {
    server.ws.send(TextEditsEvent.replies, readJsonList<Reply>(repliesFile));
  });
  server.ws.on(
    TextEditsEvent.hello,
    (_data: unknown, client: WebSocketClient) => {
      client.send(TextEditsEvent.listening, { listening: listening(root) });
      client.send(TextEditsEvent.replies, readJsonList<Reply>(repliesFile));
    },
  );
  server.ws.on(TextEditsEvent.choice, (data: unknown) => {
    try {
      appendBatch(
        join(root, FILE),
        { edits: [], choice: parseChoice(data) },
        (msg) => server.config.logger.warn(msg),
      );
    } catch (err) {
      server.config.logger.warn(
        `text edits: choice refused: ${err instanceof Error ? err.message : String(err)}`,
      );
    }
  });
}

function respond(res: ServerResponse, status: number, body: unknown): void {
  res.statusCode = status;
  res.setHeader("content-type", "application/json");
  res.end(JSON.stringify(body, null, 2));
}

async function handle(
  root: string,
  req: IncomingMessage,
  res: ServerResponse,
  warn: (msg: string) => void,
): Promise<void> {
  const file = join(root, FILE);
  if (!trustedRequest(req.headers)) {
    respond(res, 403, {
      error:
        "only the dev server's own pages, on a loopback host, may use this",
    });
    return;
  }
  if (req.method === "GET") {
    respond(res, 200, {
      listening: listening(root),
      batches: readJsonList<Batch>(file),
    });
    return;
  }
  if (req.method !== "POST") {
    respond(res, 405, { error: "GET or POST only" });
    return;
  }
  if (!req.headers.origin) {
    respond(res, 403, { error: "a POST must carry its Origin" });
    return;
  }
  if (!req.headers["content-type"]?.startsWith("application/json")) {
    respond(res, 415, { error: "content-type must be application/json" });
    return;
  }
  const batch = parseBatch(await readBody(req));
  const edits = batch.edits.map((edit) => ({
    ...edit,
    source: sourceOf(root, edit.before),
  }));
  appendBatch(file, { ...batch, edits }, warn);
  respond(res, 200, { saved: edits.length, edits });
}

/**
 * textEdits adds a text edit mode to the dev server and to nothing else: a build is untouched. A
 * page served by `astro dev` gets a toggle that lets the reader pick any text, leave a note on it
 * or rewrite it in place, and sending the edits appends them, with the page, the language and the
 * source file or message key the text was found in, to .text-edits.json at the site's root for a
 * developer to apply. Every request to the endpoint, GET included, must name a loopback host name
 * or an IP literal, and any Origin it carries must name that same host, or it is refused with 403.
 * Any other method answers 405; a POST without an Origin answers 403, and one that is not
 * application/json answers 415. Edits also arrive as a confirmed option over the dev server's
 * WebSocket. Both ways are bounded by TextEditsLimits and rebuilt from their known keys; a POST
 * body over 1 MiB, not a JSON object with an `edits` list, over a TextEditsLimits bound, with a
 * field of the wrong type or with a choice missing its id or option answers 400 with the reason,
 * any other failure (the edits file failing to be written, say) is logged and answers 500 with its
 * message, and a WebSocket choice that fails is dropped with a warning. Anyone who can reach the
 * dev server can write through either way, a peer on the network included: the proxies in front of
 * it hide the client's address. The batches are untrusted input. Over the WebSocket the page learns
 * whether a developer is listening, which is true while .text-edits.listening was touched in the
 * last 15 seconds, and receives the replies written to .text-edits.replies.json. GET returns the
 * edits file and the listening state. A missing or unparseable edits or replies file reads as
 * empty; before appending to an edits file that is not a JSON list, the integration keeps it as
 * .text-edits.unreadable-<time>.json and warns.
 */
export function textEdits(): AstroIntegration {
  return {
    name: "shellhub-text-edits",
    hooks: {
      "astro:config:setup": ({
        command,
        config,
        injectScript,
        updateConfig,
      }) => {
        if (command !== "dev") return;
        const root = fileURLToPath(config.root);
        const client = fileURLToPath(
          new URL("./textEditor.ts", import.meta.url),
        );
        injectScript("page", `import ${JSON.stringify(client)};`);
        updateConfig({
          vite: {
            plugins: [
              {
                name: "shellhub-text-edits",
                configureServer(server) {
                  server.middlewares.use(TEXT_EDITS_ENDPOINT, (req, res) => {
                    handle(root, req, res, (msg) =>
                      server.config.logger.warn(msg),
                    ).catch((err: unknown) => {
                      const message =
                        err instanceof Error ? err.message : String(err);
                      if (err instanceof InvalidRequest) {
                        respond(res, 400, { error: message });
                        return;
                      }
                      server.config.logger.error(`text edits: ${message}`);
                      respond(res, 500, { error: message });
                    });
                  });
                  openChannel(root, server);
                },
              },
            ],
          },
        });
      },
    },
  };
}

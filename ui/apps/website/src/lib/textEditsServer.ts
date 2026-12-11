import { readdirSync, readFileSync } from "node:fs";
import { isIP } from "node:net";
import { join, relative } from "node:path";
import { TextEditsLimits, type Choice, type Edit } from "./textEditsProtocol";

const SOURCE_EXTENSIONS = [".ts", ".tsx", ".astro", ".md"];
const MIN_PART_LENGTH = 8;
const NEEDLE_WORDS = 8;

/** Batch is one send from the panel as stored in the edits file. */
export interface Batch {
  sentAt: string;
  edits: Edit[];
  note?: string;
  choice?: Choice;
}

/**
 * InvalidRequest is input that fails the text edits protocol or TextEditsLimits, its message
 * saying why: the endpoint answers it with 400, and a WebSocket choice that throws it is dropped.
 */
export class InvalidRequest extends Error {}

function bounded(value: unknown, field: string, max: number): string {
  if (value === undefined || value === null) return "";
  if (typeof value !== "string") {
    throw new InvalidRequest(`${field} is not text`);
  }
  if (value.length > max) {
    throw new InvalidRequest(`${field} is longer than ${max} characters`);
  }
  return value;
}

function parseEdit(value: unknown): Edit {
  if (typeof value !== "object" || value === null) {
    throw new InvalidRequest("an edit is not an object");
  }
  const edit = value as Record<string, unknown>;
  return {
    id: bounded(edit.id, "id", TextEditsLimits.id),
    page: bounded(edit.page, "page", TextEditsLimits.page),
    lang: bounded(edit.lang, "lang", TextEditsLimits.lang),
    before: bounded(edit.before, "before", TextEditsLimits.text),
    after: bounded(edit.after, "after", TextEditsLimits.text),
    note: bounded(edit.note, "note", TextEditsLimits.note),
    context: bounded(edit.context, "context", TextEditsLimits.context),
  };
}

/**
 * parseChoice returns value as a Choice when it has an id and an option within TextEditsLimits,
 * dropping any other key, and throws InvalidRequest otherwise.
 */
export function parseChoice(value: unknown): Choice {
  if (typeof value !== "object" || value === null) {
    throw new InvalidRequest("choice is not an object");
  }
  const choice = value as Record<string, unknown>;
  const id = bounded(choice.id, "choice.id", TextEditsLimits.id);
  const option = bounded(choice.option, "choice.option", TextEditsLimits.text);
  if (!id || !option) {
    throw new InvalidRequest("choice needs an id and an option");
  }
  return { id, option };
}

/**
 * parseBatch reads a POST body into a batch without its timestamp: at most TextEditsLimits.edits
 * edits, every field within its limit, a missing edit or note field read as empty, and every
 * unknown key dropped. It throws InvalidRequest for a body that is not a JSON object with an
 * `edits` list, for more than TextEditsLimits.edits edits, for any field over its limit or of the
 * wrong type, and for a `choice` without an id or an option.
 */
export function parseBatch(body: string): Omit<Batch, "sentAt"> {
  let parsed: unknown;
  try {
    parsed = JSON.parse(body);
  } catch {
    throw new InvalidRequest("body is not JSON");
  }
  if (typeof parsed !== "object" || parsed === null) {
    throw new InvalidRequest("body is not an object");
  }
  const batch = parsed as Record<string, unknown>;
  if (!Array.isArray(batch.edits)) {
    throw new InvalidRequest("edits is not a list");
  }
  if (batch.edits.length > TextEditsLimits.edits) {
    throw new InvalidRequest(`more than ${TextEditsLimits.edits} edits`);
  }
  const note = bounded(batch.note, "note", TextEditsLimits.note);
  return {
    edits: batch.edits.map(parseEdit),
    ...(note ? { note } : {}),
    ...(batch.choice === undefined
      ? {}
      : { choice: parseChoice(batch.choice) }),
  };
}

/**
 * trustedRequest says whether a request may read or write the edits: its Host must name the
 * loopback (`localhost`, a `*.localhost` name, which browsers resolve to loopback themselves) or
 * be an IP literal, so a DNS-rebound name is refused; and an Origin, when present, must name that
 * same host, so a page on another origin is refused. A caller outside a browser controls both
 * headers, so this does not stop a peer that can reach the port.
 */
export function trustedRequest(headers: {
  host?: string;
  origin?: string;
}): boolean {
  if (!headers.host) return false;
  let hostname: string;
  try {
    hostname = new URL(`http://${headers.host}`).hostname;
  } catch {
    return false;
  }
  const bare = hostname.replace(/^\[|\]$/g, "");
  const loopbackName =
    bare === "localhost" || bare.endsWith(".localhost") || isIP(bare) !== 0;
  if (!loopbackName) return false;
  if (headers.origin === undefined) return true;
  try {
    return new URL(headers.origin).host === headers.host;
  } catch {
    return false;
  }
}

function readMessages(path: string): Record<string, unknown> {
  try {
    const parsed: unknown = JSON.parse(readFileSync(path, "utf8"));
    return typeof parsed === "object" && parsed !== null
      ? (parsed as Record<string, unknown>)
      : {};
  } catch {
    return {};
  }
}

function readLines(path: string): string[] {
  try {
    return readFileSync(path, "utf8").split("\n");
  } catch {
    return [];
  }
}

function list<T>(read: () => T[]): T[] {
  try {
    return read();
  } catch {
    return [];
  }
}

function sourceFiles(dir: string): string[] {
  return list(() => readdirSync(dir, { recursive: true, withFileTypes: true }))
    .filter(
      (entry) =>
        entry.isFile() &&
        SOURCE_EXTENSIONS.some((ext) => entry.name.endsWith(ext)) &&
        !entry.parentPath.includes("/paraglide") &&
        !entry.parentPath.includes("__tests__"),
    )
    .map((entry) => join(entry.parentPath, entry.name));
}

/**
 * sourceOf names where text comes from under the site's root, trying in order, each step across
 * every messages/<locale>.json in sorted order before the next step: a message equal to it
 * (`messages/en.json → key`); the messages of at least eight characters it contains, joined
 * (`messages/en.json → a + b`); the first file under src/ holding its first eight words
 * (`src/x.tsx:12`). A directory it cannot list or a file it cannot read or parse is skipped, so a
 * messages file left half-edited mid-round does not fail the lookup. It returns undefined for empty
 * text or when none matches, and never throws.
 */
export function sourceOf(root: string, text: string): string | undefined {
  if (!text) return undefined;
  const messagesDir = join(root, "messages");
  const files = list(() => readdirSync(messagesDir))
    .filter((name) => name.endsWith(".json"))
    .sort()
    .map((name) => ({
      name,
      messages: readMessages(join(messagesDir, name)),
    }));
  for (const { name, messages } of files) {
    const key = Object.keys(messages).find((k) => messages[k] === text);
    if (key) return `messages/${name} → ${key}`;
  }
  for (const { name, messages } of files) {
    const parts = Object.keys(messages).filter((k) => {
      const value = messages[k];
      return (
        typeof value === "string" &&
        value.length >= MIN_PART_LENGTH &&
        text.includes(value)
      );
    });
    if (parts.length > 0) return `messages/${name} → ${parts.join(" + ")}`;
  }
  const needle = text.split(/\s+/).slice(0, NEEDLE_WORDS).join(" ");
  for (const file of sourceFiles(join(root, "src"))) {
    const lines = readLines(file);
    const line = lines.findIndex((l) => l.includes(needle));
    if (line >= 0) return `${relative(root, file)}:${line + 1}`;
  }
  return undefined;
}

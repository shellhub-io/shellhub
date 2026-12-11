/** TEXT_EDITS_ENDPOINT is the dev server path the panel posts edits to and polls. */
export const TEXT_EDITS_ENDPOINT = "/__text-edits";

/** TextEditsEvent names the messages the panel and the dev server exchange over Vite's WebSocket. */
export const TextEditsEvent = {
  hello: "text-edits:hello",
  listening: "text-edits:listening",
  replies: "text-edits:replies",
  choice: "text-edits:choice",
} as const;

/**
 * TextEditsLimits bounds what the dev server stores: the most edits a batch carries, and the
 * longest value each field holds. A text the panel picks is at most `text` long.
 */
export const TextEditsLimits = {
  edits: 50,
  text: 800,
  note: 2000,
  page: 200,
  lang: 10,
  id: 260,
  context: 300,
} as const;

/** Edit is one text the reader picked: where it is, what it said, what it says now, and a note. */
export interface Edit {
  id: string;
  page: string;
  lang: string;
  before: string;
  after: string;
  note: string;
  context: string;
  source?: string;
}

/** Choice is the option the reader confirmed for the reply to the edit with that id. */
export interface Choice {
  id: string;
  option: string;
}

/**
 * Reply is a developer's answer to an edit: a message, options the reader can pick from, and
 * whether it was applied; `text` is the wording now on the page once applied.
 */
export interface Reply {
  id: string;
  reply?: string;
  options?: string[];
  status?: "answered" | "applied";
  text?: string;
}

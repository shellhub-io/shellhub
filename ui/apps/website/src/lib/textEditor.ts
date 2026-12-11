import {
  TEXT_EDITS_ENDPOINT,
  TextEditsEvent,
  TextEditsLimits,
  type Edit,
  type Reply,
} from "./textEditsProtocol";

type TextEdit = Edit & {
  path?: string;
  status?: "draft" | "sent";
  chosen?: string;
  picked?: string;
};

const STORE = "shellhub-text-edits";
const HIDDEN_STORE = "shellhub-text-edits-hidden";
const LISTEN_POLL_MS = 5000;
const REBIND_DELAY_MS = 200;

const replies = new Map<string, Reply>();

const ids = new WeakMap<Element, string>();
const placed = new Map<string, Element>();
let repliesKnown = false;
const firstText = new WeakMap<Element, string>();
const elements = new Map<string, Element>();
let editing = false;
let selected: Element | null = null;
let hovered: Element | null = null;

function hash(text: string): string {
  let h = 0;
  for (const ch of text) h = (h * 31 + ch.codePointAt(0)!) >>> 0;
  return h.toString(36);
}

function load(): TextEdit[] {
  try {
    return JSON.parse(localStorage.getItem(STORE) ?? "[]") as TextEdit[];
  } catch {
    return [];
  }
}

function save(edits: TextEdit[]): void {
  try {
    localStorage.setItem(STORE, JSON.stringify(edits));
  } catch {
    return;
  }
}

function meaningful(e: TextEdit): boolean {
  return e.after !== e.before || e.note.trim() !== "";
}

function pending(edits = load()): TextEdit[] {
  return edits.filter((e) => e.status !== "sent" && meaningful(e));
}

function sent(edits = load()): TextEdit[] {
  return edits.filter((e) => e.status === "sent");
}

function pageEdits(edits = load()): TextEdit[] {
  return edits.filter((e) => e.page === location.pathname && meaningful(e));
}

function textOf(el: Element): string {
  return (el.textContent ?? "").replace(/\s+/g, " ").trim();
}

function setText(el: Element, text: string): void {
  if (textOf(el) === text) return;
  const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
  const parts: Text[] = [];
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    if (node.textContent?.trim()) parts.push(node as Text);
  }
  if (parts.length === 1) {
    parts[0].data = text;
    return;
  }
  el.textContent = text;
}

function contextOf(el: Element): string {
  const section = el.closest("section, header, footer, nav, main, article");
  const heading = section?.querySelector("h1, h2, h3");
  const where = section ? section.tagName.toLowerCase() : "page";
  const title =
    heading && heading !== el
      ? ` "${heading.textContent?.trim().slice(0, 80)}"`
      : "";
  return `<${el.tagName.toLowerCase()}> in ${where}${title}`;
}

function editableFrom(target: Element): Element | null {
  let el: Element = target;
  while (
    el.parentElement &&
    getComputedStyle(el).display.startsWith("inline")
  ) {
    el = el.parentElement;
  }
  const text = textOf(el);
  if (!text || text.length > TextEditsLimits.text) return null;
  return el;
}

function idOf(text: string, index: number): string {
  return `${location.pathname}#${hash(text)}~${index}`;
}

function bind(el: Element, id: string): void {
  const holder = elements.get(id);
  if (holder && holder !== el && ids.get(holder) === id) ids.delete(holder);
  ids.set(el, id);
  elements.set(id, el);
}

function waitingIds(): Set<string> {
  return new Set(
    pageEdits()
      .filter((e) => !placed.get(e.id)?.isConnected)
      .map((e) => e.id),
  );
}

function freeIndex(text: string, waiting: Set<string>): number {
  let index = 0;
  while (
    elements.get(idOf(text, index))?.isConnected ||
    waiting.has(idOf(text, index))
  ) {
    index += 1;
  }
  return index;
}

function expectedText(edit: TextEdit): string {
  const reply = replies.get(edit.id);
  return reply?.status === "applied" && reply.text ? reply.text : edit.before;
}

function assignIds(): void {
  for (const [id, el] of elements) {
    if (!el.isConnected) elements.delete(id);
  }
  const waiting = waitingIds();
  for (const el of document.body.querySelectorAll("*")) {
    if (host.contains(el) || ids.has(el)) continue;
    if (!el.textContent?.trim() || editableFrom(el) !== el) continue;
    idFor(el, waiting);
  }
}

function watchReplacements(): void {
  let pending: ReturnType<typeof setTimeout> | undefined;
  const rebind = () => {
    pending = undefined;
    const ready = pageEdits().some((e) => {
      const was = placed.get(e.id);
      if (was) return !was.isConnected;
      const el = atPath(e.path);
      return el !== undefined && textOf(el) === expectedText(e);
    });
    if (!ready) return;
    assignIds();
    markPage();
    render();
  };
  new MutationObserver((records) => {
    if (records.every((r) => host.contains(r.target))) return;
    if (pending === undefined) pending = setTimeout(rebind, REBIND_DELAY_MS);
  }).observe(document.body, { childList: true, subtree: true });
}

function idFor(el: Element, waiting = waitingIds()): string {
  const known = ids.get(el);
  if (known) return known;
  const text = textOf(el);
  const id = idOf(text, freeIndex(text, waiting));
  firstText.set(el, text);
  bind(el, id);
  return id;
}

const host = document.createElement("div");
host.setAttribute("data-text-editor", "");
const root = host.attachShadow({ mode: "open" });
root.innerHTML = `
<style>
  :host { all: initial; }
  * { box-sizing: border-box; font: 13px/1.45 "IBM Plex Sans", system-ui, sans-serif; }
  .bar { position: fixed; right: 16px; bottom: 16px; z-index: 2147483000; display: flex; align-items: center; gap: 8px; background: #1e2127; border: 1px solid #3a3f4b; border-radius: 999px; padding: 6px 8px 6px 12px; color: #e1e4ea; box-shadow: 0 12px 32px -8px rgba(0,0,0,.6); }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: #5c616d; }
  .dot.on { background: #82a568; box-shadow: 0 0 0 3px rgba(130,165,104,.25); }
  .listen { color: #8b8f99; font-size: 12px; }
  button { cursor: pointer; border-radius: 999px; border: 1px solid #3a3f4b; background: #22252b; color: #e1e4ea; padding: 6px 12px; }
  button:hover { border-color: #5c616d; }
  button:disabled { opacity: .45; cursor: default; }
  button.primary { background: #bf8c5d; border-color: #bf8c5d; color: #111; font-weight: 600; }
  button.ghost { background: none; border-color: transparent; color: #93a1e3; padding: 2px 6px; }
  .panel { position: fixed; right: 16px; bottom: 64px; z-index: 2147483000; width: min(440px, calc(100vw - 32px)); max-height: 70vh; display: flex; flex-direction: column; background: #1e2127; border: 1px solid #3a3f4b; border-radius: 14px; color: #e1e4ea; box-shadow: 0 16px 40px -8px rgba(0,0,0,.6); }
  .panel[hidden] { display: none; }
  .head { display: flex; align-items: center; justify-content: space-between; padding: 12px 14px; border-bottom: 1px solid #2c2f36; }
  .head h4 { margin: 0; font-weight: 600; font-size: 14px; }
  .hint { color: #8b8f99; margin: 0; padding: 10px 14px; border-bottom: 1px solid #2c2f36; font-size: 12px; }
  .list { overflow: auto; padding: 4px 14px; flex: 1; }
  .empty { color: #8b8f99; padding: 18px 0; text-align: center; }
  .page { margin: 10px 0 4px; font: 600 11px/1.3 "IBM Plex Mono", monospace; color: #8b8f99; letter-spacing: .04em; }
  .item { border: 1px solid #2c2f36; border-radius: 10px; padding: 8px 10px; margin: 6px 0; cursor: pointer; }
  .item:hover { border-color: #5c616d; }
  .item.on { border-color: #bf8c5d; }
  .before { color: #8b8f99; text-decoration: line-through; white-space: pre-wrap; }
  .after { color: #82a568; white-space: pre-wrap; }
  .same { color: #c9ccd3; white-space: pre-wrap; }
  .note-line { color: #bf8c5d; white-space: pre-wrap; margin-top: 4px; }
  .note-line::before { content: "✎ "; }
  .meta { color: #5c616d; font-size: 11px; margin-top: 4px; }
  .foot { padding: 10px 14px; border-top: 1px solid #2c2f36; }
  textarea { width: 100%; background: #18191b; color: #e1e4ea; border: 1px solid #3a3f4b; border-radius: 8px; padding: 8px; resize: vertical; min-height: 38px; }
  textarea:focus { outline: none; border-color: #bf8c5d; }
  .row { display: flex; gap: 8px; justify-content: space-between; align-items: center; margin-top: 8px; }
  .status { color: #82a568; font-size: 12px; }
  .status.err { color: #d8737b; }
  .pop { position: fixed; z-index: 2147483001; width: min(360px, calc(100vw - 32px)); background: #1e2127; border: 1px solid #bf8c5d; border-radius: 12px; padding: 10px; color: #e1e4ea; box-shadow: 0 16px 40px -8px rgba(0,0,0,.6); }
  .pop[hidden] { display: none; }
  .pop .meta { margin: 0 0 6px; }
  .pop .row { margin-top: 8px; }
  kbd { font: 11px "IBM Plex Mono", monospace; background: #2c2f36; border-radius: 4px; padding: 1px 5px; }
  .section { display: flex; justify-content: space-between; align-items: center; margin: 14px 0 2px; font-weight: 600; font-size: 12px; color: #c9ccd3; }
  .reply { margin-top: 8px; padding: 8px; border-radius: 8px; background: #18191b; border-left: 2px solid #93a1e3; white-space: pre-wrap; }
  .reply-by { font-size: 11px; color: #93a1e3; margin-bottom: 2px; }
  .opts { display: flex; flex-direction: column; gap: 6px; margin-top: 6px; }
  .opt { text-align: left; border-radius: 8px; padding: 6px 8px; white-space: pre-wrap; }
  .opt::before { content: "○ "; color: #5c616d; }
  .opt.picked { border-color: #bf8c5d; }
  .opt.picked::before { content: "● "; color: #bf8c5d; }
  .opt.chosen { border-color: #82a568; color: #82a568; }
  .opt.chosen::before { content: "✓ "; color: #82a568; }
  .choice-row { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-top: 8px; }
  .choice-state { font-size: 12px; color: #8b8f99; }
  .choice-state.sent { color: #82a568; }
  .badge { display: inline-block; font-size: 11px; border-radius: 999px; padding: 1px 8px; margin-left: 6px; }
  .badge.waiting { background: #2c2f36; color: #8b8f99; }
  .badge.applied { background: rgba(130,165,104,.2); color: #82a568; }
  .item.applied { border-color: rgba(130,165,104,.5); }
</style>
<div class="panel" hidden>
  <div class="head"><h4>Text edits</h4><button class="ghost close">Close</button></div>
  <p class="hint">Click a text to select it, then write a note or press <kbd>Edit</kbd>. Double-click edits straight away. <kbd>Esc</kbd> deselects, then leaves edit mode. <kbd>Alt+Shift+E</kbd> hides or shows this.</p>
  <div class="list"></div>
  <div class="foot">
    <textarea class="general" placeholder="A note about all of these (optional)"></textarea>
    <div class="row"><span class="status"></span><button class="primary send">Send to Claude</button></div>
  </div>
</div>
<div class="pop" hidden>
  <div class="meta"></div>
  <textarea class="note" placeholder="Note on this text (optional)"></textarea>
  <div class="row">
    <span><button class="ghost edit">Edit text</button><button class="ghost revert" hidden>Undo edit</button></span>
    <button class="done">Done</button>
  </div>
</div>
<div class="bar">
  <span class="dot"></span><span class="listen">Not listening</span>
  <button class="toggle">Edit text</button>
  <button class="count" hidden></button>
  <button class="ghost hide" title="Hide. Alt+Shift+E brings it back." aria-label="Hide the text editor">×</button>
</div>
`;

const q = <T extends Element>(sel: string) => root.querySelector<T>(sel)!;
const panel = q<HTMLDivElement>(".panel");
const list = q<HTMLDivElement>(".list");
const toggle = q<HTMLButtonElement>(".toggle");
const count = q<HTMLButtonElement>(".count");
const general = q<HTMLTextAreaElement>(".general");
const status = q<HTMLSpanElement>(".status");
const send = q<HTMLButtonElement>(".send");
const pop = q<HTMLDivElement>(".pop");
const popMeta = q<HTMLDivElement>(".pop .meta");
const popNote = q<HTMLTextAreaElement>(".pop .note");
general.maxLength = TextEditsLimits.note;
popNote.maxLength = TextEditsLimits.note;
const popEdit = q<HTMLButtonElement>(".pop .edit");
const popRevert = q<HTMLButtonElement>(".pop .revert");
const popDone = q<HTMLButtonElement>(".pop .done");
const dot = q<HTMLSpanElement>(".dot");
const listen = q<HTMLSpanElement>(".listen");
const hide = q<HTMLButtonElement>(".hide");

function hiddenStored(): boolean {
  try {
    return localStorage.getItem(HIDDEN_STORE) === "1";
  } catch {
    return false;
  }
}

function setHidden(on: boolean): void {
  if (on) setEditing(false);
  host.style.display = on ? "none" : "";
  try {
    if (on) localStorage.setItem(HIDDEN_STORE, "1");
    else localStorage.removeItem(HIDDEN_STORE);
  } catch {
    return;
  }
}

function paint(
  el: Element,
  kind: "hover" | "selected" | "marked" | "applied" | "none",
) {
  const html = el as HTMLElement;
  html.style.outlineOffset = "3px";
  html.style.borderRadius = "3px";
  html.style.outline = {
    hover: "2px dashed rgba(191,140,93,.7)",
    selected: "2px solid #bf8c5d",
    marked: "1px solid rgba(191,140,93,.55)",
    applied: "1px solid rgba(130,165,104,.8)",
    none: "",
  }[kind];
}

function stateOf(el: Element): "selected" | "marked" | "applied" | "none" {
  if (el === selected) return "selected";
  const id = ids.get(el);
  if (!id) return "none";
  if (replies.get(id)?.status === "applied") return "applied";
  return load().some((e) => e.id === id && meaningful(e)) ? "marked" : "none";
}

function rest(el: Element): void {
  const state = stateOf(el);
  paint(el, state === "selected" ? "none" : state);
}

const LANDMARKS = "main, header, footer";

function pathOf(el: Element): string {
  const anchor = el.parentElement?.closest(LANDMARKS) ?? document.body;
  const tag = anchor.tagName.toLowerCase();
  const nth = [...document.querySelectorAll(tag)].indexOf(anchor);
  const steps: number[] = [];
  for (let node: Element = el; node !== anchor;) {
    const parent = node.parentElement;
    if (!parent) break;
    steps.unshift([...parent.children].indexOf(node));
    node = parent;
  }
  return [`${tag}:${nth}`, ...steps].join("/");
}

function atPath(path: string | undefined): Element | undefined {
  if (!path) return undefined;
  const [anchorKey, ...steps] = path.split("/");
  const [tag, nth] = anchorKey.split(":");
  let node: Element | undefined =
    tag === "body"
      ? document.body
      : document.querySelectorAll(tag)[Number(nth)];
  for (const step of steps) {
    node = node?.children[Number(step)];
    if (!node) return undefined;
  }
  return node;
}

function reads(el: Element, text: string): boolean {
  return textOf(el) === text || firstText.get(el) === text;
}

function blocksReading(text: string, claimed: Set<Element>): Element[] {
  return [...elements.values()].filter(
    (el) => el.isConnected && !claimed.has(el) && reads(el, text),
  );
}

function markPage(): void {
  const isApplied = (edit: TextEdit) =>
    replies.get(edit.id)?.status === "applied";
  const edits = pageEdits().sort(
    (a, b) => Number(isApplied(a)) - Number(isApplied(b)),
  );
  const claimed = new Set<Element>();
  const targets: { edit: TextEdit; el: Element; applied: boolean }[] = [];
  const claim = (edit: TextEdit, el: Element | undefined, applied: boolean) => {
    if (!el) return;
    claimed.add(el);
    targets.push({ edit, el, applied });
  };
  const byPath = new Set<TextEdit>();
  for (const edit of edits) {
    const text = expectedText(edit);
    const el = atPath(edit.path);
    if (!text || !el || claimed.has(el)) continue;
    if (isApplied(edit) ? textOf(el) !== text : !reads(el, text)) continue;
    claim(edit, el, isApplied(edit));
    byPath.add(edit);
  }
  for (const edit of edits) {
    const text = expectedText(edit);
    if (byPath.has(edit) || !text) continue;
    const pathTarget = atPath(edit.path);
    if (edit.path && !pathTarget) continue;
    if (edit.status === "sent" && !repliesKnown) continue;
    claim(edit, blocksReading(text, claimed)[0], isApplied(edit));
  }
  const found = new Set(targets.map((t) => t.edit.id));
  for (const edit of edits) {
    if (!found.has(edit.id) && !placed.get(edit.id)?.isConnected) {
      placed.delete(edit.id);
    }
  }
  for (const { edit, el, applied } of targets) {
    if (el === selected) continue;
    bind(el, edit.id);
    placed.set(edit.id, el);
    if (!applied) setText(el, edit.after);
    rest(el);
  }
}

function upsert(el: Element, patch: Partial<TextEdit>): TextEdit {
  const id = idFor(el);
  placed.set(id, el);
  const edits = load();
  let edit = edits.find((e) => e.id === id);
  if (!edit) {
    const before = textOf(el);
    edit = {
      id,
      page: location.pathname,
      lang: document.documentElement.lang,
      before,
      after: before,
      note: "",
      context: contextOf(el),
      path: pathOf(el),
    };
    edits.push(edit);
  } else if (
    Object.keys(patch).length === 0 &&
    !meaningful(edit) &&
    edit.status !== "sent"
  ) {
    const before = textOf(el);
    Object.assign(edit, {
      before,
      after: before,
      context: contextOf(el),
      path: pathOf(el),
    });
  }
  const current = edit;
  const changed = (Object.keys(patch) as (keyof TextEdit)[]).some(
    (key) => current[key] !== patch[key],
  );
  if (changed && edit.status === "sent") {
    edit.status = "draft";
    edit.chosen = undefined;
    edit.picked = undefined;
  }
  Object.assign(edit, patch);
  save(edits);
  render();
  return edit;
}

function placePop(el: Element): void {
  const r = el.getBoundingClientRect();
  pop.hidden = false;
  const h = pop.offsetHeight;
  const below = r.bottom + 8 + h < innerHeight;
  pop.style.top = `${below ? r.bottom + 8 : Math.max(8, r.top - 8 - h)}px`;
  pop.style.left = `${Math.min(Math.max(8, r.left), innerWidth - pop.offsetWidth - 8)}px`;
}

function select(el: Element | null): void {
  if (selected && selected !== el) {
    finishEdit(selected);
    const leaving = selected;
    selected = null;
    rest(leaving);
  }
  selected = el;
  if (!el) {
    pop.hidden = true;
    render();
    return;
  }
  const edit = upsert(el, {});
  paint(el, "selected");
  popMeta.textContent = edit.context;
  popNote.value = edit.note;
  popRevert.hidden = edit.after === edit.before;
  placePop(el);
  popNote.focus();
}

function beginEdit(el: Element): void {
  const html = el as HTMLElement;
  if (html.getAttribute("contenteditable")) return;
  html.setAttribute("contenteditable", "plaintext-only");
  html.focus();
  pop.hidden = true;
}

function finishEdit(el: Element): void {
  const html = el as HTMLElement;
  if (!html.getAttribute("contenteditable")) return;
  html.removeAttribute("contenteditable");
  const edit = upsert(el, { after: textOf(el) });
  popRevert.hidden = edit.after === edit.before;
}

function el<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  className: string,
  text?: string,
): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function itemFor(edit: TextEdit, all: TextEdit[]): HTMLDivElement {
  const reply = replies.get(edit.id);
  const item = el("div", "item");
  if (elements.get(edit.id) === selected && selected) item.classList.add("on");
  if (reply?.status === "applied") item.classList.add("applied");
  if (edit.after !== edit.before) {
    item.append(
      el("div", "before", edit.before),
      el("div", "after", edit.after),
    );
  } else {
    item.append(el("div", "same", edit.before));
  }
  if (edit.note.trim()) item.append(el("div", "note-line", edit.note.trim()));
  const meta = el("div", "meta", `${edit.lang} · ${edit.context}`);
  if (edit.status === "sent") {
    meta.append(
      reply?.status === "applied"
        ? el("span", "badge applied", "applied")
        : reply
          ? el("span", "badge waiting", "answered")
          : el("span", "badge waiting", "sent"),
    );
  }
  const remove = el("button", "ghost", "Remove");
  remove.addEventListener("click", (e) => {
    e.stopPropagation();
    const node = elements.get(edit.id);
    if (node) {
      if (edit.after !== edit.before && reply?.status !== "applied") {
        setText(node, edit.before);
      }
      paint(node, "none");
      if (node === selected) select(null);
    }
    save(all.filter((x) => x.id !== edit.id));
    render();
  });
  meta.append(" ", remove);
  item.append(meta);
  if (reply?.reply || reply?.options?.length) {
    const box = el("div", "reply");
    box.append(el("div", "reply-by", "Claude"));
    if (reply.reply) box.append(el("div", "", reply.reply));
    if (reply.options?.length) {
      const opts = el("div", "opts");
      const picked = edit.picked ?? edit.chosen;
      for (const option of reply.options) {
        const button = el("button", "opt", option);
        if (option === edit.chosen && option === picked) {
          button.classList.add("chosen");
        } else if (option === picked) {
          button.classList.add("picked");
        }
        button.addEventListener("click", (e) => {
          e.stopPropagation();
          pick(edit, option);
        });
        opts.append(button);
      }
      const row = el("div", "choice-row");
      const unsent = picked !== undefined && picked !== edit.chosen;
      row.append(
        el(
          "span",
          edit.chosen && !unsent ? "choice-state sent" : "choice-state",
          unsent
            ? "Not sent yet"
            : edit.chosen
              ? "Choice sent"
              : "Pick one, then send it",
        ),
      );
      const confirm = el("button", "primary", "Send choice");
      confirm.disabled = !unsent;
      confirm.addEventListener("click", (e) => {
        e.stopPropagation();
        if (picked) choose(edit, picked);
      });
      row.append(confirm);
      box.append(opts, row);
    }
    item.append(box);
  }
  item.addEventListener("click", () => {
    const node = elements.get(edit.id);
    if (node) {
      node.scrollIntoView({ block: "center", behavior: "smooth" });
      if (editing) select(node);
    } else if (edit.page !== location.pathname) {
      location.assign(edit.page);
    }
  });
  return item;
}

function byPage(edits: TextEdit[], all: TextEdit[]): HTMLElement[] {
  const pages = [...new Set(edits.map((e) => e.page))].sort((a, b) =>
    a === location.pathname
      ? -1
      : b === location.pathname
        ? 1
        : a.localeCompare(b),
  );
  return pages.flatMap((page) => [
    el(
      "div",
      "page",
      page === location.pathname ? `${page} (this page)` : page,
    ),
    ...edits.filter((e) => e.page === page).map((e) => itemFor(e, all)),
  ]);
}

function render(): void {
  const all = load();
  const drafts = pending(all);
  const done = sent(all);
  count.hidden = drafts.length === 0;
  count.textContent = `${drafts.length} to send`;
  const nodes: HTMLElement[] = [];
  if (drafts.length > 0) {
    nodes.push(el("div", "section", "To send"), ...byPage(drafts, all));
  } else {
    nodes.push(
      el(
        "div",
        "empty",
        editing
          ? "Nothing to send. Click a text on the page."
          : "Nothing to send. Press Edit text to start.",
      ),
    );
  }
  if (done.length > 0) {
    const head = el("div", "section", "Sent");
    const clear = el("button", "ghost", "Clear");
    clear.addEventListener("click", () => {
      save(load().filter((e) => e.status !== "sent"));
      render();
    });
    head.append(clear);
    nodes.push(head, ...byPage(done, all));
  }
  list.replaceChildren(...nodes);
}

function pick(edit: TextEdit, option: string): void {
  save(load().map((e) => (e.id === edit.id ? { ...e, picked: option } : e)));
  render();
}

function choose(edit: TextEdit, option: string): void {
  save(
    load().map((e) =>
      e.id === edit.id ? { ...e, chosen: option, picked: undefined } : e,
    ),
  );
  if (import.meta.hot) {
    import.meta.hot.send(TextEditsEvent.choice, { id: edit.id, option });
  } else {
    void fetch(TEXT_EDITS_ENDPOINT, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({ edits: [], choice: { id: edit.id, option } }),
    });
  }
  render();
}

function setEditing(on: boolean): void {
  editing = on;
  toggle.classList.toggle("primary", on);
  toggle.textContent = on ? "Done editing" : "Edit text";
  panel.hidden = !on;
  if (!on) {
    select(null);
    if (hovered) rest(hovered);
    hovered = null;
  }
  status.textContent = "";
  render();
}

function overLimit(edits: TextEdit[]): string | undefined {
  if (edits.length > TextEditsLimits.edits) {
    return `${edits.length} texts to send; send at most ${TextEditsLimits.edits} at a time.`;
  }
  const long = edits.find((e) => e.after.length > TextEditsLimits.text);
  if (long) {
    return `"${long.before.slice(0, 40)}" is rewritten past ${TextEditsLimits.text} characters.`;
  }
  return undefined;
}

async function submit(): Promise<void> {
  const edits = pending();
  if (edits.length === 0 && !general.value.trim()) {
    status.className = "status err";
    status.textContent = "Nothing to send.";
    return;
  }
  const problem = overLimit(edits);
  if (problem) {
    status.className = "status err";
    status.textContent = `Not sent: ${problem}`;
    return;
  }
  send.disabled = true;
  try {
    const response = await fetch(TEXT_EDITS_ENDPOINT, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        edits: edits.map(
          ({
            status: _status,
            chosen: _chosen,
            picked: _picked,
            path: _path,
            ...edit
          }) => edit,
        ),
        note: general.value.trim() || undefined,
      }),
    });
    if (!response.ok) {
      const { error } = (await response.json()) as { error?: string };
      throw new Error(error ?? `answered ${response.status}`);
    }
    const sentIds = new Set(edits.map((e) => e.id));
    save(
      load().map((e) =>
        sentIds.has(e.id) ? { ...e, status: "sent" as const } : e,
      ),
    );
    general.value = "";
    select(null);
    status.className = "status";
    status.textContent = dot.classList.contains("on")
      ? `Sent ${edits.length}. Claude is on it.`
      : `Sent ${edits.length}. Saved for Claude to read later.`;
  } catch (err) {
    status.className = "status err";
    status.textContent = `Not sent: ${err instanceof Error ? err.message : "unknown error"}`;
  } finally {
    send.disabled = false;
  }
}

function showListening(on: boolean): void {
  dot.classList.toggle("on", on);
  listen.textContent = on ? "Claude is listening" : "Not listening";
}

function showReplies(list: Reply[]): void {
  repliesKnown = true;
  replies.clear();
  for (const reply of list) replies.set(reply.id, reply);
  markPage();
  for (const [id, node] of elements) {
    if (node !== selected && ids.get(node) === id) rest(node);
  }
  render();
}

async function pollListening(): Promise<void> {
  try {
    const response = await fetch(TEXT_EDITS_ENDPOINT);
    const { listening } = (await response.json()) as { listening: boolean };
    showListening(listening);
  } catch {
    showListening(false);
  }
}

document.addEventListener(
  "click",
  (e) => {
    if (!editing || e.composedPath().includes(host)) return;
    const target = e.target instanceof Element ? e.target : null;
    if (!target) return;
    e.preventDefault();
    e.stopPropagation();
    const el = editableFrom(target);
    if (!el) return;
    if (el === selected && el.getAttribute("contenteditable")) return;
    select(el);
  },
  true,
);

document.addEventListener(
  "dblclick",
  (e) => {
    if (!editing || e.composedPath().includes(host)) return;
    e.preventDefault();
    const el = e.target instanceof Element ? editableFrom(e.target) : null;
    if (!el) return;
    if (el !== selected) select(el);
    beginEdit(el);
  },
  true,
);

document.addEventListener("mouseover", (e) => {
  if (!editing || e.composedPath().includes(host)) return;
  const el = e.target instanceof Element ? editableFrom(e.target) : null;
  if (hovered && hovered !== el) {
    if (hovered === selected) paint(hovered, "selected");
    else rest(hovered);
  }
  hovered = el;
  if (el && el !== selected && !el.getAttribute("contenteditable"))
    paint(el, "hover");
});

document.addEventListener(
  "keydown",
  (e) => {
    if (!editing) return;
    if (e.key === "Escape") {
      if (selected?.getAttribute("contenteditable")) {
        const edit = load().find((x) => x.id === ids.get(selected!));
        setText(selected, edit?.after ?? textOf(selected));
        finishEdit(selected);
        placePop(selected);
      } else if (selected) {
        select(null);
      } else {
        setEditing(false);
      }
    } else if (
      e.key === "Enter" &&
      (e.ctrlKey || e.metaKey) &&
      selected?.getAttribute("contenteditable")
    ) {
      e.preventDefault();
      finishEdit(selected);
      placePop(selected);
    }
  },
  true,
);

document.addEventListener(
  "focusout",
  (e) => {
    const el = e.target instanceof Element ? e.target : null;
    if (el && el === selected && el.getAttribute("contenteditable")) {
      finishEdit(el);
      placePop(el);
    }
  },
  true,
);

toggle.addEventListener("click", () => setEditing(!editing));
hide.addEventListener("click", () => setHidden(true));
document.addEventListener("keydown", (e) => {
  if (e.altKey && e.shiftKey && e.code === "KeyE") {
    e.preventDefault();
    setHidden(host.style.display !== "none");
  }
});
q<HTMLButtonElement>(".close").addEventListener("click", () =>
  setEditing(false),
);
count.addEventListener("click", () => {
  if (!editing) setEditing(true);
  else panel.hidden = !panel.hidden;
});
popNote.addEventListener("input", () => {
  if (selected) upsert(selected, { note: popNote.value });
});
popEdit.addEventListener("click", () => {
  if (selected) beginEdit(selected);
});
popRevert.addEventListener("click", () => {
  if (!selected) return;
  const edit = load().find((x) => x.id === ids.get(selected!));
  if (edit) {
    setText(selected, edit.before);
    upsert(selected, { after: edit.before });
  }
  popRevert.hidden = true;
});
popDone.addEventListener("click", () => select(null));
send.addEventListener("click", () => void submit());
addEventListener("resize", () => {
  if (selected && !pop.hidden) placePop(selected);
});
addEventListener(
  "scroll",
  () => {
    if (selected && !pop.hidden) placePop(selected);
  },
  { passive: true },
);

if (hiddenStored()) host.style.display = "none";
document.body.append(host);
assignIds();
markPage();
render();
watchReplacements();
if (import.meta.hot) {
  import.meta.hot.on(TextEditsEvent.listening, (data: { listening: boolean }) =>
    showListening(data.listening),
  );
  import.meta.hot.on(TextEditsEvent.replies, (data: Reply[]) =>
    showReplies(data),
  );
  import.meta.hot.send(TextEditsEvent.hello);
} else {
  repliesKnown = true;
  markPage();
  void pollListening();
  setInterval(() => void pollListening(), LISTEN_POLL_MS);
}

export {};

/**
 * The address a page is served at: no trailing slash, no `.html`, no `index`. A site built as
 * files reads `/introduction.html` while the page is served, and linked, as `/introduction`.
 */
export const normalizePath = (pathname: string): string =>
  pathname
    .replace(/\.html$/, "")
    .replace(/(^|\/)index$/, "")
    .replace(/\/+$/, "") || "/";

/** The Markdown copy of a page, written beside its HTML for agents to read. */
export const markdownPath = (pathname: string): string => {
  const path = normalizePath(pathname);
  return path === "/" ? "/index.md" : `${path}.md`;
};

/**
 * The page a Markdown address is the copy of, the inverse of `markdownPath`: `/connect.md` →
 * `/connect`, `/index.md` → `/`. Returns undefined for an address that is not Markdown.
 */
export const pageOfMarkdown = (pathname: string): string | undefined => {
  if (!pathname.endsWith(".md")) return undefined;
  return normalizePath(pathname.slice(0, -".md".length));
};

/**
 * The address that opens a new chat with `assistant`, prompted to read the Markdown copy of
 * `pathname` on `site`, the released origin. A page that exists only on an unreleased build is
 * therefore one the assistant cannot read.
 */
export const askAssistant = (
  site: string,
  assistant: "chatgpt" | "claude",
  pathname: string,
): string => {
  const prompt = `Read from ${site}${markdownPath(pathname)} so I can ask questions about its contents`;
  const url =
    assistant === "chatgpt"
      ? new URL("https://chatgpt.com/?hint=search")
      : new URL("https://claude.ai/new");
  url.searchParams.set("q", prompt);
  return url.toString();
};

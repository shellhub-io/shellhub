import { existsSync, readFileSync, writeFileSync } from "node:fs";
import type { IncomingMessage, ServerResponse } from "node:http";
import type { AddressInfo } from "node:net";
import { join } from "node:path";
import type { RenderedPage } from "./markdown";
import { markdownPath, normalizePath, pageOfMarkdown } from "./paths";

/**
 * How a site turns one of its pages into Markdown. render receives the page's HTML and its path,
 * and returns undefined for a page that has no Markdown copy. accept, when given, keeps a path out
 * of the copies before its HTML is read.
 */
export interface MarkdownSite {
  render: (html: string, path: string) => RenderedPage | undefined;
  accept?: (path: string) => boolean;
}

/**
 * A Connect-style middleware for a dev server that answers `/<page>.md` with the Markdown copy of
 * `/<page>`, fetching the page from the same server so the copy matches what it renders. address
 * is read on every request because the server may not be listening yet when the middleware is
 * registered. A request it cannot answer, including one for a page render declines, goes on to
 * next; a failed fetch goes to next as an error.
 */
export const markdownMiddleware =
  (
    site: MarkdownSite,
    address: () => AddressInfo | string | null | undefined,
  ) =>
  (
    req: IncomingMessage,
    res: ServerResponse,
    next: (error?: unknown) => void,
  ): void => {
    const answer = async () => {
      const path = pageOfMarkdown(
        new URL(req.url ?? "/", "http://dev").pathname,
      );
      const listening = address();
      if (
        !path ||
        (site.accept && !site.accept(path)) ||
        !listening ||
        typeof listening === "string"
      ) {
        next();
        return;
      }

      const page = await fetch(`http://127.0.0.1:${listening.port}${path}`);
      const rendered = page.ok
        ? site.render(await page.text(), path)
        : undefined;
      if (!rendered) {
        next();
        return;
      }

      res.setHeader("content-type", "text/markdown; charset=utf-8");
      res.end(rendered.markdown);
    };
    answer().catch(next);
  };

/**
 * Writes a Markdown copy beside every built page the site accepts and renders
 * (`/pricing.html` → `/pricing.md`) and returns the rendered pages by path, in the order of
 * pathnames, for the caller to build its index from. before, when given, sees each page's HTML
 * first and may return a replacement, which is written back to the HTML file. A pathname with no
 * built HTML file is skipped.
 */
export const writeMarkdownCopies = (
  site: MarkdownSite & { before?: (html: string, path: string) => string },
  root: string,
  pathnames: string[],
): Map<string, RenderedPage> => {
  const rendered = new Map<string, RenderedPage>();
  for (const pathname of pathnames) {
    const path = normalizePath(`/${pathname}`);
    if (site.accept && !site.accept(path)) continue;

    const file = join(root, path === "/" ? "index.html" : `${path}.html`);
    if (!existsSync(file)) continue;

    const html = readFileSync(file, "utf-8");
    if (site.before) {
      const replaced = site.before(html, path);
      if (replaced !== html) writeFileSync(file, replaced);
    }

    const page = site.render(html, path);
    if (!page) continue;

    writeFileSync(join(root, markdownPath(path)), page.markdown);
    rendered.set(path, page);
  }
  return rendered;
};

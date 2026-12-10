import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import type { AstroIntegration } from "astro";
import {
  markdownMiddleware,
  writeMarkdownCopies,
  type MarkdownSite,
} from "@shellhub/agents/build";
import { renderPage, type RenderedPage } from "@shellhub/agents/markdown";
import { markdownPath } from "@shellhub/agents/paths";
import { SITE } from "./site";

const CONTENT = "main";

const SUMMARY = `# ShellHub

> ShellHub is an open-source, centralized SSH gateway for reaching Linux devices that have no
> public address. A small agent on each device dials out to the ShellHub server, so a device behind
> NAT, a firewall or a cellular network is reachable from any standard SSH client, with no inbound
> port and no VPN.

- Every page below has a Markdown copy at its address plus \`.md\`, which is what the links point to.
- The documentation, with its own index, is at https://docs.shellhub.io/llms.txt.
`;

const absoluteUrl = (path: string): string =>
  path === "/" ? `${SITE}/` : `${SITE}${path}`;

const entry = (page: RenderedPage, path: string): string =>
  `- [${page.title}](${SITE}${markdownPath(path)})${page.description ? `: ${page.description}` : ""}`;

const llmsTxt = (pages: Map<string, RenderedPage>): string =>
  [
    SUMMARY,
    `## Pages\n\n${[...pages].map(([path, page]) => entry(page, path)).join("\n")}\n`,
  ].join("\n");

const website: MarkdownSite = {
  accept: (path) => !path.endsWith("/404"),
  render: (html, path) =>
    renderPage(html, absoluteUrl(path), { content: CONTENT }),
};

/**
 * The Astro integration that makes the built website readable by agents, the same way the
 * documentation is. After the build it writes a Markdown copy of every page beside its HTML
 * (`/pricing` → `/pricing.md`), read from the page's main element, then `/llms.txt`. The 404 pages
 * get neither. The dev server answers the same Markdown addresses by rendering the page on
 * request.
 */
export function agents(): AstroIntegration {
  return {
    name: "@shellhub/website:agents",
    hooks: {
      "astro:server:setup": ({ server }) => {
        server.middlewares.use(
          markdownMiddleware(website, () => server.httpServer?.address()),
        );
      },
      "astro:build:done": ({ dir, pages, logger }) => {
        const root = fileURLToPath(dir);
        const rendered = writeMarkdownCopies(
          website,
          root,
          pages.map((p) => p.pathname),
        );

        writeFileSync(join(root, "llms.txt"), llmsTxt(rendered));
        logger.info(`wrote ${rendered.size} Markdown pages and llms.txt`);
      },
    },
  };
}

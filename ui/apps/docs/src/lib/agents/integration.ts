import { appendFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import type { AstroIntegration } from "astro";
import type { SidebarSection } from "@/data/sidebar";
import { absoluteUrl, isIndexable, isStableChannel } from "../seo";
import { withFaqSchema } from "./faq";
import { llmsFullTxt, llmsTxt } from "./llms";
import { renderPage } from "@shellhub/agents/markdown";
import {
  markdownMiddleware,
  writeMarkdownCopies,
  type MarkdownSite,
} from "@shellhub/agents/build";

const NOINDEX_HEADERS = `
/*
  x-robots-tag: noindex
`;

const docs: MarkdownSite = {
  accept: isIndexable,
  render: (html, path) => renderPage(html, absoluteUrl(path)),
};

/**
 * The Astro integration that makes the built site readable by agents. After the build it writes a
 * Markdown copy of every documentation page beside its HTML (`/connect` → `/connect.md`), then
 * `/llms.txt` and `/llms-full.txt` from those copies in the order of `sections`, and publishes the questions of a page marked
 * `schema: faq` as FAQPage structured data. A build of any channel but `stable` also
 * sends `x-robots-tag: noindex` on every response, Markdown and text included. The dev server
 * answers the same Markdown addresses by rendering the page on request, so `/connect.md` works
 * before any build.
 */
export function agents({
  channel,
  sections,
}: {
  channel: string | undefined;
  sections: SidebarSection[];
}): AstroIntegration {
  return {
    name: "@shellhub/docs:agents",
    hooks: {
      "astro:server:setup": ({ server }) => {
        server.middlewares.use(
          markdownMiddleware(docs, () => server.httpServer?.address()),
        );
      },
      "astro:build:done": ({ dir, pages, logger }) => {
        const root = fileURLToPath(dir);
        const rendered = writeMarkdownCopies(
          { ...docs, before: withFaqSchema },
          root,
          pages.map((p) => p.pathname),
        );

        writeFileSync(join(root, "llms.txt"), llmsTxt(sections, rendered));
        writeFileSync(
          join(root, "llms-full.txt"),
          llmsFullTxt(sections, rendered),
        );
        logger.info(
          `wrote ${rendered.size} Markdown pages, llms.txt and llms-full.txt`,
        );

        if (!isStableChannel(channel)) {
          appendFileSync(join(root, "_headers"), NOINDEX_HEADERS);
          logger.info(
            "marked every response noindex: this is not a stable build",
          );
        }
      },
    },
  };
}

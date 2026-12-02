import type { Element, ElementContent } from "hast";
import { fromHtml } from "hast-util-from-html";
import { matches, select, selectAll } from "hast-util-select";
import { toMdast } from "hast-util-to-mdast";
import { toText } from "hast-util-to-text";
import { gfmToMarkdown } from "mdast-util-gfm";
import { toMarkdown } from "mdast-util-to-markdown";

/** A built page read back as what an agent needs: what it is called, what it says, and where. */
export interface RenderedPage {
  title: string;
  description: string;
  url: string;
  markdown: string;
}

const NOISE = [
  "script",
  "style",
  "template",
  "noscript",
  "button",
  "input",
  "select",
  "dialog",
  "svg",
  ".replay-bar",
  "[hidden]",
  "[aria-hidden=true]",
].join(", ");

const PHRASING = new Set([
  "a",
  "span",
  "code",
  "strong",
  "em",
  "b",
  "i",
  "small",
  "kbd",
]);

const isPhrasing = (node: ElementContent | undefined): boolean =>
  node?.type === "element" && PHRASING.has(node.tagName);

const tidy = (node: Element): void => {
  if (node.tagName === "pre") return;
  const kept = node.children.filter((child) => child.type !== "comment");
  node.children = kept.flatMap<ElementContent>((child, i) =>
    isPhrasing(child) && isPhrasing(kept[i + 1])
      ? [child, { type: "text", value: " " }]
      : [child],
  );
  for (const child of node.children) if (child.type === "element") tidy(child);
};

const text = (node: Element | undefined, property: string): string => {
  const value = node?.properties[property];
  return typeof value === "string" ? value.trim() : "";
};

const element = (tagName: string, children: ElementContent[]): Element => ({
  type: "element",
  tagName,
  properties: {},
  children,
});

const replace = (
  tree: Element,
  test: (node: Element) => boolean,
  by: (node: Element) => ElementContent[],
): void => {
  tree.children = tree.children.flatMap<ElementContent>((child) => {
    if (child.type !== "element") return [child];
    if (test(child)) return by(child);

    replace(child, test, by);
    return [child];
  });
};

const absolutize = (article: Element, base: string): void => {
  for (const [selector, property] of [
    ["a[href]", "href"],
    ["img[src]", "src"],
    ["source[src]", "src"],
  ] as const) {
    for (const node of selectAll(selector, article)) {
      const value = text(node, property);
      if (value) node.properties[property] = new URL(value, base).href;
    }
  }
};

const labelCodeBlocks = (article: Element): void => {
  for (const pre of selectAll("pre[data-language]", article)) {
    const language = text(pre, "dataLanguage");
    const code = select("code", pre);
    if (code && language && language !== "plaintext")
      code.properties.className = [`language-${language}`];
  }
};

const describeFigures = (article: Element): void => {
  replace(
    article,
    (node) =>
      node.properties.role === "img" && Boolean(text(node, "ariaLabel")),
    (node) => [
      element("p", [
        element("em", [{ type: "text", value: text(node, "ariaLabel") }]),
      ]),
    ],
  );
};

const labelClips = (article: Element): void => {
  for (const video of selectAll("video[aria-label]", article)) {
    video.children.push({ type: "text", value: text(video, "ariaLabel") });
  }
};

const quoteCallouts = (article: Element): void => {
  for (const callout of selectAll("aside.callout", article)) {
    callout.tagName = "blockquote";
    const head = select(".callout-head", callout);
    if (head)
      head.children = [
        element("strong", [{ type: "text", value: toText(head).trim() }]),
      ];
  }
};

/**
 * Reads a page a site built and returns its content as Markdown, with every link and image made
 * absolute against `url`. The content is the first element matching `content`, `article.prose` by
 * default, which is the documentation layout's article; returns undefined for a page with none.
 * Scripts, controls and anything hidden, marked aria-hidden or marked data-markdown-skip are left
 * out; so is SVG, except an element with role="img" and an aria-label, which becomes its label in
 * italics. So are the comments a server renderer leaves between pieces of text. Two inline
 * elements side by side outside a pre (a, span, code, strong, em, b, i, small or kbd), which a
 * page lays out apart with CSS, are kept apart with a space. The title is the content's first h1,
 * or the document's <title> without one; the description is the meta description's content.
 */
export const renderPage = (
  html: string,
  url: string,
  { content = "article.prose" }: { content?: string } = {},
): RenderedPage | undefined => {
  const tree = fromHtml(html);
  const article = select(content, tree);
  if (!article) return undefined;

  const heading = select("h1", article);
  const title = (
    heading ? toText(heading) : toText(select("title", tree) ?? tree)
  ).trim();
  const description = text(select("meta[name=description]", tree), "content");

  replace(
    article,
    (node) => node.properties.dataMarkdownSkip !== undefined,
    () => [],
  );
  describeFigures(article);
  replace(
    article,
    (node) => node.properties.dataShotZoom !== undefined,
    (node) => node.children,
  );
  replace(
    article,
    (node) => matches(NOISE, node),
    () => [],
  );
  tidy(article);
  labelClips(article);
  quoteCallouts(article);
  labelCodeBlocks(article);
  absolutize(article, url);

  const markdown = toMarkdown(
    toMdast({ type: "root", children: article.children }),
    {
      bullet: "-",
      emphasis: "_",
      fences: true,
      rule: "-",
      extensions: [gfmToMarkdown()],
    },
  ).trim();

  return { title, description, url, markdown: `${markdown}\n` };
};

import {
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
  existsSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { writeMarkdownCopies } from "../build";
import type { RenderedPage } from "../markdown";

const page = (path: string): RenderedPage => ({
  title: path,
  description: "",
  url: `https://example.test${path}`,
  markdown: `# ${path}\n`,
});

let root: string;

beforeEach(() => {
  root = mkdtempSync(join(tmpdir(), "agents-build-"));
  writeFileSync(join(root, "index.html"), "<html>home</html>");
  writeFileSync(join(root, "pricing.html"), "<html>pricing</html>");
  writeFileSync(join(root, "draft.html"), "<html>draft</html>");
});

afterEach(() => rmSync(root, { recursive: true, force: true }));

describe("writeMarkdownCopies", () => {
  it("writes a copy beside each built page and returns them by path", () => {
    const rendered = writeMarkdownCopies(
      { render: (_html, path) => page(path) },
      root,
      ["", "pricing"],
    );

    expect([...rendered.keys()]).toEqual(["/", "/pricing"]);
    expect(readFileSync(join(root, "pricing.md"), "utf-8")).toBe(
      "# /pricing\n",
    );
  });

  it("leaves out a page the site does not accept or render, and one with no HTML", () => {
    const rendered = writeMarkdownCopies(
      {
        accept: (path) => path !== "/draft",
        render: (_html, path) => (path === "/" ? undefined : page(path)),
      },
      root,
      ["", "draft", "pricing", "missing"],
    );

    expect([...rendered.keys()]).toEqual(["/pricing"]);
    expect(existsSync(join(root, "draft.md"))).toBe(false);
    expect(existsSync(join(root, "index.md"))).toBe(false);
  });

  it("writes back the HTML that before replaces, and renders the original", () => {
    const seen: string[] = [];
    writeMarkdownCopies(
      {
        before: (html) => html.replace("pricing", "pricing + schema"),
        render: (html, path) => {
          seen.push(html);
          return page(path);
        },
      },
      root,
      ["pricing"],
    );

    expect(readFileSync(join(root, "pricing.html"), "utf-8")).toBe(
      "<html>pricing + schema</html>",
    );
    expect(seen).toEqual(["<html>pricing</html>"]);
  });
});

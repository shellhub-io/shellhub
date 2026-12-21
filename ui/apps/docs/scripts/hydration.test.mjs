import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { remark } from "remark";
import remarkMdx from "remark-mdx";
import { afterEach, describe, expect, it } from "vitest";
import { astroHydrationDirectives } from "./check-astro-hydration.mjs";
import remarkLintDocsNoHydration from "./remark-lint-docs-no-hydration.mjs";

const roots = [];
const script = fileURLToPath(
  new URL("./check-astro-hydration.mjs", import.meta.url),
);

afterEach(() => {
  for (const root of roots.splice(0)) rmSync(root, { recursive: true });
});

function site(files) {
  const root = mkdtempSync(join(tmpdir(), "docs-hydration-"));
  roots.push(root);
  for (const [path, content] of Object.entries(files)) {
    const file = join(root, path);
    mkdirSync(join(file, ".."), { recursive: true });
    writeFileSync(file, content);
  }
  return root;
}

async function mdxHydration(source) {
  const file = await remark()
    .use(remarkMdx)
    .use(remarkLintDocsNoHydration)
    .process(source);
  return file.messages.map(({ ruleId, line, column, reason }) => ({
    ruleId,
    line,
    column,
    reason,
  }));
}

function directive(line, column, name) {
  return expect.objectContaining({
    ruleId: "docs-no-hydration",
    line,
    column,
    reason: expect.stringContaining(name),
  });
}

describe("astroHydrationDirectives", () => {
  it("reports each client directive with its position", () => {
    const source = [
      "---",
      'import Tabs from "./Tabs";',
      "---",
      "<div>",
      "  <Tabs client:load />",
      '  {open && <Tabs client:only="react" />}',
      "</div>",
    ].join("\n");

    expect(astroHydrationDirectives(source)).toEqual([
      { name: "client:load", line: 5, column: 9 },
      { name: "client:only", line: 6, column: 18 },
    ]);
  });

  it("counts columns in characters after non-ASCII text", () => {
    expect(
      astroHydrationDirectives("<p>Olá — <Tabs client:idle /></p>"),
    ).toEqual([{ name: "client:idle", line: 1, column: 16 }]);
  });

  it("accepts components without a client directive", () => {
    expect(
      astroHydrationDirectives('<Tabs class="tabs" data-client="load" />'),
    ).toEqual([]);
  });
});

describe("check-astro-hydration", () => {
  it("reports directives in nested .astro files only and fails", () => {
    const root = site({
      "components/Page.astro": "<div>\n  <Tabs client:load />\n</div>\n",
      "components/Clean.astro": "<Tabs />\n",
      "pages/guide.mdx": "<Tabs client:load />\n",
    });

    const result = spawnSync(process.execPath, [script, root], {
      cwd: root,
      encoding: "utf8",
    });

    expect(result.status).toBe(1);
    expect(result.stderr.trim().split("\n")).toEqual([
      expect.stringMatching(
        /^components\/Page\.astro:2:9: .*client:\* directive.*: client:load$/,
      ),
    ]);
  });

  it("passes a tree without directives", () => {
    const root = site({ "Page.astro": "<Tabs />\n" });

    const result = spawnSync(process.execPath, [script, root], {
      encoding: "utf8",
    });

    expect(result.status).toBe(0);
    expect(result.stderr).toBe("");
  });
});

describe("remarkLintDocsNoHydration", () => {
  it("reports a client directive on a block and an inline component", async () => {
    const messages = await mdxHydration(
      ["<Tabs client:visible />", "", "Text <Badge client:idle /> here."].join(
        "\n",
      ),
    );

    expect(messages).toEqual([
      directive(1, 7, "client:visible"),
      directive(3, 13, "client:idle"),
    ]);
  });

  it("reports a client directive inside expressions and ESM", async () => {
    const messages = await mdxHydration(
      [
        "{open && <Tabs client:load />}",
        "",
        "<Wrapper item={<Badge client:idle />} />",
        "",
        "export const X = <Tabs client:visible />",
      ].join("\n"),
    );

    expect(messages).toEqual([
      directive(1, 16, "client:load"),
      directive(3, 23, "client:idle"),
      directive(5, 24, "client:visible"),
    ]);
  });

  it("accepts components without a client directive", async () => {
    expect(
      await mdxHydration(
        '<Tabs title="Install" item={<Badge />} />\n\n{open && <Tabs />}',
      ),
    ).toEqual([]);
  });
});

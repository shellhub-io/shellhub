import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterEach, describe, expect, it } from "vitest";
import { checkLinks, externalLinks } from "./check-links.mjs";

const roots = [];
const script = fileURLToPath(new URL("./check-links.mjs", import.meta.url));

function runExternal(root) {
  return spawnSync(process.execPath, [script, "--external", root], {
    encoding: "utf8",
    maxBuffer: 64 * 1024 * 1024,
  });
}

afterEach(() => {
  for (const root of roots.splice(0)) rmSync(root, { recursive: true });
});

describe("externalLinks", () => {
  it("returns unique HTTP links without local, mail, or data URLs", () => {
    const root = site({
      "index.html": [
        '<a href="https://example.com/guide">External</a>',
        '<a href="https://example.com/guide">Duplicate</a>',
        '<a href="/guide">Local</a>',
        '<a href="mailto:help@example.com">Mail</a>',
        '<img src="data:image/png;base64,eA==">',
      ].join(""),
    });

    expect(externalLinks(root)).toEqual(["https://example.com/guide"]);
  });
});

describe("check-links --external", () => {
  it("writes every URL through a pipe for a large site", () => {
    const urls = Array.from(
      { length: 5000 },
      (_, index) => `https://example.com/page-${index}`,
    );
    const root = site({
      "index.html": urls.map((url) => `<a href="${url}">Page</a>`).join(""),
    });

    const result = runExternal(root);

    expect(result.status).toBe(0);
    expect(result.stdout.trimEnd().split("\n")).toEqual([...urls].sort());
    expect(result.stderr).toContain("5000 external links found");
  });

  it("exits 1 with empty stdout when the site has no external URLs", () => {
    const root = site({ "index.html": '<a href="/guide">Local</a>' });

    const result = runExternal(root);

    expect(result.status).toBe(1);
    expect(result.stdout).toBe("");
    expect(result.stderr).toContain(`${root}: no external links found`);
  });
});

function site(files) {
  const root = mkdtempSync(join(tmpdir(), "docs-links-"));
  roots.push(root);
  for (const [path, contents] of Object.entries(files)) {
    const file = join(root, path);
    mkdirSync(join(file, ".."), { recursive: true });
    writeFileSync(file, contents);
  }
  return root;
}

describe("checkLinks", () => {
  it("resolves extensionless links against pages built as files", () => {
    const root = site({
      "connect.html":
        '<a href="/manage/devices#tags">Devices</a><a href="ssh-clients">Clients</a>',
      "manage/devices.html": '<h2 id="tags">Tags</h2>',
      "ssh-clients.html": "<h1>Clients</h1>",
    });

    expect(checkLinks(root).errors).toEqual([]);
  });

  it("accepts local routes, fragments, assets, and external URLs", () => {
    const root = site({
      "index.html":
        '<a href="/guide/#install">Guide</a><a href="https://example.com">External</a>',
      "guide/index.html": '<h1 id="install">Install</h1><img src="/image.png">',
      "image.png": "image",
    });

    expect(checkLinks(root).errors).toEqual([]);
  });

  it("reports missing routes, fragments, and assets", () => {
    const root = site({
      "index.html":
        '<a href="/missing">Missing</a><a href="/guide/#missing">Fragment</a>',
      "guide/index.html":
        '<h1 id="install">Install</h1><img src="/missing.png">',
    });

    expect(checkLinks(root).errors).toEqual([
      "/: /guide/#missing has no matching fragment",
      "/: /missing does not exist",
      "/guide/: /missing.png does not exist",
    ]);
  });

  it("fails a site with no HTML pages", () => {
    const root = site({ "image.png": "image" });

    expect(checkLinks(root)).toEqual({
      pages: 0,
      links: 0,
      errors: [`${root}: no HTML pages found`],
    });
  });

  it("fails a site whose pages have no internal links", () => {
    const root = site({
      "index.html": '<a href="https://example.com">External</a>',
    });

    expect(checkLinks(root)).toEqual({
      pages: 1,
      links: 0,
      errors: [`${root}: no internal links found`],
    });
  });

  it("counts the pages and internal links it checks", () => {
    const root = site({
      "index.html":
        '<a href="/guide/">Guide</a><a href="https://example.com">External</a>',
      "guide/index.html": '<a href="/">Home</a><img src="/image.png">',
      "image.png": "image",
    });

    expect(checkLinks(root)).toEqual({ pages: 2, links: 3, errors: [] });
  });
});

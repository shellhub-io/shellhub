import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { resolve, relative, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { JSDOM } from "jsdom";

const localOrigin = "https://docs.shellhub.io";
const resourceSelector = [
  "a[href]",
  "area[href]",
  "audio[src]",
  "iframe[src]",
  "img[src]",
  "link[href]",
  "script[src]",
  "source[src]",
  "video[src]",
].join(",");

function filesUnder(directory) {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = resolve(directory, entry.name);
    return entry.isDirectory() ? filesUnder(path) : [path];
  });
}

function routeFor(root, file) {
  const path = relative(root, file).split(sep).join("/");
  if (path === "index.html") return "/";
  if (path.endsWith("/index.html")) return `/${path.slice(0, -10)}`;
  if (path.endsWith(".html")) return `/${path.slice(0, -5)}`;
  return `/${path}`;
}

function targetFor(root, pathname) {
  const decoded = decodeURIComponent(pathname).replace(/^\/+/, "");
  const direct = resolve(root, decoded);
  const candidates = pathname.endsWith("/")
    ? [resolve(direct, "index.html")]
    : [direct, `${direct}.html`, resolve(direct, "index.html")];
  return candidates.find(
    (candidate) => existsSync(candidate) && statSync(candidate).isFile(),
  );
}

export function checkLinks(rootDirectory) {
  const root = resolve(rootDirectory);
  const htmlFiles = filesUnder(root).filter((file) => file.endsWith(".html"));
  const documents = new Map();
  const errors = [];
  let links = 0;

  const documentFor = (file) => {
    if (!documents.has(file)) {
      documents.set(
        file,
        new JSDOM(readFileSync(file, "utf8")).window.document,
      );
    }
    return documents.get(file);
  };

  for (const file of htmlFiles) {
    const document = documentFor(file);
    const route = routeFor(root, file);

    for (const element of document.querySelectorAll(resourceSelector)) {
      const attribute = element.hasAttribute("href") ? "href" : "src";
      const value = element.getAttribute(attribute)?.trim();
      if (!value) continue;

      const url = new URL(value, `${localOrigin}${route}`);
      if (url.origin !== localOrigin) continue;

      links += 1;
      const target = targetFor(root, url.pathname);
      if (!target) {
        errors.push(`${route}: ${value} does not exist`);
        continue;
      }

      if (url.hash && target.endsWith(".html")) {
        const id = decodeURIComponent(url.hash.slice(1));
        const ids = new Set(
          [...documentFor(target).querySelectorAll("[id]")].map(
            (node) => node.id,
          ),
        );
        if (id && !ids.has(id))
          errors.push(`${route}: ${value} has no matching fragment`);
      }
    }
  }

  if (htmlFiles.length === 0)
    errors.push(`${rootDirectory}: no HTML pages found`);
  else if (links === 0)
    errors.push(`${rootDirectory}: no internal links found`);

  return {
    pages: htmlFiles.length,
    links,
    errors: [...new Set(errors)].sort(),
  };
}

export function externalLinks(rootDirectory) {
  const root = resolve(rootDirectory);
  const links = filesUnder(root)
    .filter((file) => file.endsWith(".html"))
    .flatMap((file) => {
      const document = new JSDOM(readFileSync(file, "utf8")).window.document;
      return [...document.querySelectorAll(resourceSelector)]
        .map((element) => {
          const attribute = element.hasAttribute("href") ? "href" : "src";
          return element.getAttribute(attribute)?.trim();
        })
        .filter(Boolean)
        .map((value) => new URL(value, localOrigin))
        .filter(
          (url) =>
            url.origin !== localOrigin &&
            ["http:", "https:"].includes(url.protocol),
        )
        .map(String);
    });
  return [...new Set(links)].sort();
}

if (
  process.argv[1] &&
  resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  if (process.argv[2] === "--external") {
    const root = process.argv[3] ?? "dist";
    const links = externalLinks(root);
    for (const link of links) console.log(link);
    console.error(`${links.length} external links found`);
    if (links.length === 0) {
      console.error(`${root}: no external links found`);
      process.exitCode = 1;
    }
  } else {
    const { pages, links, errors } = checkLinks(process.argv[2] ?? "dist");
    console.log(`${pages} pages, ${links} internal links checked`);
    if (errors.length > 0) {
      for (const error of errors) console.error(error);
      process.exitCode = 1;
    }
  }
}

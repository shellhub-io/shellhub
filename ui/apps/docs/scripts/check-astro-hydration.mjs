import { readdirSync, readFileSync } from "node:fs";
import { relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { parse } from "@astrojs/compiler-rs";
import { hydrationMessage, jsxHydrationAttributes } from "./hydration.mjs";

function astroFilesUnder(directory) {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const path = resolve(directory, entry.name);
    if (entry.isDirectory()) return astroFilesUnder(path);
    return entry.name.endsWith(".astro") ? [path] : [];
  });
}

function lineAndColumn(source, offset) {
  const before = source.slice(0, offset).split("\n");
  return { line: before.length, column: before.at(-1).length + 1 };
}

export function astroHydrationDirectives(source) {
  return [...jsxHydrationAttributes(parse(source).ast)].map(
    ({ name, node }) => ({
      name,
      ...lineAndColumn(source, node.start),
    }),
  );
}

export function checkAstroHydration(rootDirectory) {
  const root = resolve(rootDirectory);
  return astroFilesUnder(root).flatMap((file) =>
    astroHydrationDirectives(readFileSync(file, "utf8")).map((directive) => ({
      file: relative(process.cwd(), file),
      ...directive,
    })),
  );
}

if (
  process.argv[1] &&
  resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  const errors = checkAstroHydration(process.argv[2] ?? "src");
  for (const { file, line, column, name } of errors) {
    console.error(`${file}:${line}:${column}: ${hydrationMessage}: ${name}`);
  }
  if (errors.length > 0) process.exitCode = 1;
}

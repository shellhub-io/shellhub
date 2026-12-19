import { existsSync, readFileSync, readdirSync, rmSync } from "node:fs";
import { extname, join } from "node:path";
import { SHOTS_DIR, shotImageFile } from "./paths";

/** Which of `ids` have no PNG on disk yet. */
export function missingShotImages(publicDir: string, ids: string[]): string[] {
  return ids.filter((id) => !existsSync(join(publicDir, shotImageFile(id))));
}

/**
 * The image directories the docs own outright. Everything in them exists to be
 * shown by a page, so anything no page asks for is a leftover.
 */
const OWNED_DIRS = [SHOTS_DIR, "img/manual"];

const TEXT = new Set([".html", ".css", ".js", ".json", ".xml", ".txt"]);

function* walk(dir: string): Generator<string> {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name);

    if (entry.isDirectory()) yield* walk(path);
    else yield path;
  }
}

function referencedImages(outDir: string): Set<string> {
  const found = new Set<string>();
  if (!existsSync(outDir)) return found;

  for (const file of walk(outDir)) {
    if (!TEXT.has(extname(file))) continue;

    for (const [path] of readFileSync(file, "utf-8").matchAll(
      /\/img\/[\w./-]+/g,
    )) {
      found.add(path);
    }
  }

  return found;
}

function ownedImages(publicDir: string): string[] {
  return OWNED_DIRS.flatMap((dir) => {
    const path = join(publicDir, dir);
    if (!existsSync(path)) return [];

    return readdirSync(path).map((file) => `${dir}/${file}`);
  });
}

/**
 * unreferencedImages returns the entries directly inside the owned directories,
 * of any type, a subdirectory included, whose `/`-prefixed path no text file
 * under `outDir` mentions; `[]` when the owned directories hold no entry. It
 * throws when they hold entries and none is mentioned, and filesystem errors
 * propagate.
 */
export function unreferencedImages(
  publicDir: string,
  outDir: string,
): string[] {
  const owned = ownedImages(publicDir);
  const referenced = referencedImages(outDir);
  const orphans = owned.filter((file) => !referenced.has(`/${file}`));

  if (owned.length > 0 && orphans.length === owned.length) {
    throw new Error(
      `no page in ${outDir} references any of the ${owned.length} images in ${OWNED_DIRS.join(", ")}`,
    );
  }

  return orphans.sort();
}

/** Delete files under `publicDir`, tolerating ones already gone. */
export function removeImages(publicDir: string, files: string[]): void {
  for (const file of files) rmSync(join(publicDir, file), { force: true });
}

/**
 * Same split as the registry: the integration and the component load in
 * different module graphs, and Vite inlines `process.env` reads during the SSR
 * transform, so the dev server's state has to travel on `globalThis`. The
 * integration supplies `publicDir` because only it knows which project is being
 * served: resolving it relative to the component would resolve against this app
 * even when another one is building.
 */
const DEV: unique symbol = Symbol.for("@shellhub/docs:shots:dev");

type Host = typeof globalThis & { [DEV]?: { publicDir: string } };

/** Hand the dev server the public directory the render-time check reads. */
export function serveShotsInDev(publicDir: string): void {
  (globalThis as Host)[DEV] = { publicDir };
}

const warned = new Set<string>();

/**
 * The dev server never fires `astro:build:done`, so an author writing a page
 * would get no signal until they ran a build. Warning from the render is the
 * only hook `astro dev` runs.
 */
export function warnMissingShotImageInDev(id: string): void {
  const dev = (globalThis as Host)[DEV];
  if (!dev || warned.has(id)) return;
  if (missingShotImages(dev.publicDir, [id]).length === 0) return;

  warned.add(id);
  console.warn(`[shots] no image captured yet for: ${id}`);
}

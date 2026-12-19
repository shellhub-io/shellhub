import type { ShotDeclaration } from "./manifest";

const REGISTRY: unique symbol = Symbol.for("@shellhub/docs:shots");

type Host = typeof globalThis & { [REGISTRY]?: ShotDeclaration[] };

function store(): ShotDeclaration[] {
  const host = globalThis as Host;
  host[REGISTRY] ??= [];

  return host[REGISTRY];
}

/** Add a declaration, called by `<Shot>` as the page renders. */
export function recordShot(declaration: ShotDeclaration): void {
  store().push(declaration);
}

/** Everything declared since the last reset. */
export function collectShots(): ShotDeclaration[] {
  return [...store()];
}

/** Drop what a previous build recorded, so a rebuild starts empty. */
export function resetShots(): void {
  store().length = 0;
}

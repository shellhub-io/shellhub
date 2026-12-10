/**
 * TextOf is the shape of a translation of T: every string of T, at the same key or position, and
 * nothing else. Keys that hold an identifier, an icon or a number are left out of a translation,
 * so the English value stays.
 */
export type TextOf<T> = T extends string
  ? string
  : T extends (...args: never[]) => unknown
    ? never
    : T extends readonly (infer U)[]
      ? readonly TextOf<U>[]
      : T extends object
        ? { readonly [K in keyof T]?: TextOf<T[K]> }
        : never;

/**
 * overlay returns base with every string that text gives replaced by it, matching objects by key
 * and lists by position. A key or item text leaves out keeps base's value. Throws an Error when
 * text names a key base lacks, puts a string where base has none or a non-string where base has a
 * string, or gives a list of another length, since a page may pair an item with a fact by its
 * position and a dropped item is a dropped claim.
 */
export function overlay<T>(base: T, text: TextOf<T> | undefined): T {
  return walk(base, text, "") as T;
}

function walk(base: unknown, text: unknown, where: string): unknown {
  if (text === undefined) return base;
  if (typeof base === "string") {
    if (typeof text !== "string")
      throw new Error(`${where}: expected a string`);
    return text;
  }
  if (Array.isArray(base)) {
    if (!Array.isArray(text) || text.length !== base.length) {
      throw new Error(`${where}: expected a list of ${base.length}`);
    }
    return base.map((item, i) => walk(item, text[i], `${where}[${i}]`));
  }
  if (base && typeof base === "object" && typeof text === "object") {
    const out: Record<string, unknown> = { ...base };
    for (const [key, value] of Object.entries(text as object)) {
      if (!(key in base)) throw new Error(`${where}.${key}: not in the base`);
      out[key] = walk(
        (base as Record<string, unknown>)[key],
        value,
        `${where}.${key}`,
      );
    }
    return out;
  }
  throw new Error(`${where}: cannot translate a ${typeof base}`);
}

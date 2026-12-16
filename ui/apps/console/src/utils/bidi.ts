/**
 * Wraps text in Unicode first-strong isolate marks, the plain-text form of a `bdi` element, for a
 * string prop that cannot hold one: right-to-left characters inside the text then cannot reorder
 * the words around it.
 */
export function isolate(text: string): string {
  return `\u2068${text}\u2069`;
}

/**
 * The name to show for an AI client: the name it registered, or a fallback when that name is
 * empty, as it is once the server strips the characters that render as nothing.
 */
export function clientDisplayName(name: string): string {
  return name.trim() === "" ? "An unnamed AI client" : name;
}

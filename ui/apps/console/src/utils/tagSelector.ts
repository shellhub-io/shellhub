/**
 * The most tags a rule that selects devices, or a provisioning key, holds: the bound the API
 * checks on access policies, public keys, firewall rules and provisioning keys.
 */
export const MAX_SELECTOR_TAGS = 16;

/**
 * The most characters a value a tag holds or selects may have, the bound the API checks.
 */
export const MAX_TAG_VALUE_LENGTH = 256;

/**
 * One entry of a rule that selects devices by tag: the tag's name, and the value a device must
 * hold under it, or undefined to select the tag under any value.
 */
export type TagSelector = { name: string; value?: string };

/**
 * Splits an entry as the API takes it, a tag name alone or a name, `=` and a value, into its parts.
 * The first `=` splits, so a value may hold another one. A tag name never holds `=`.
 */
export function parseTagSelector(entry: string): TagSelector {
  const at = entry.indexOf("=");
  if (at < 0) return { name: entry };

  return { name: entry.slice(0, at), value: entry.slice(at + 1) };
}

/**
 * Joins a selector into the entry the API takes: the name alone when it selects any value.
 */
export function formatTagSelector({ name, value }: TagSelector): string {
  return value === undefined ? name : `${name}=${value}`;
}

/**
 * The entry a tag read back from a rule stands for, so an edit form starts from what the rule
 * selects. A null or absent value selects the tag under any value.
 */
export function tagSelectorEntry(tag: {
  name: string;
  value?: string | null;
}): string {
  return formatTagSelector({ name: tag.name, value: tag.value ?? undefined });
}

/**
 * How a selector entry reads in the console: `site = lisbon`, or the name alone.
 */
export function tagSelectorLabel(entry: string): string {
  return tagLabel(parseTagSelector(entry));
}

/**
 * How a tag read back from a rule reads in the console, as tagSelectorLabel reads its entry. A null
 * or absent value selects the tag under any value, so the name stands alone.
 */
export function tagLabel(tag: { name: string; value?: string | null }): string {
  return tag.value == null ? tag.name : `${tag.name} = ${tag.value}`;
}

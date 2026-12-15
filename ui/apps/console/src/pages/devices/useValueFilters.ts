import { useState } from "react";
import { MAX_VALUE_FILTERS, type TagValueFilter } from "@/hooks/useDevices";

function parseValueFilter(entry: string): TagValueFilter[] {
  const separator = entry.indexOf("=");
  if (separator <= 0) return [];
  return [
    { name: entry.slice(0, separator), value: entry.slice(separator + 1) },
  ];
}

/**
 * The value filters a list of name=value entries names, as the Devices page keeps them in its URL.
 * An entry without a name is dropped, and only the first MAX_VALUE_FILTERS are kept.
 */
export function valueFiltersOf(entries: string[]): TagValueFilter[] {
  return entries.flatMap(parseValueFilter).slice(0, MAX_VALUE_FILTERS);
}

/**
 * The Devices page's value filters, read from filters.values and written through setFilters. add
 * replaces the filter on the same tag, and refuses a filter past MAX_VALUE_FILTERS, setting limitHit
 * until the filters next change. clear drops every tag and value filter. renameTag and removeTag
 * follow a tag renamed or deleted in Manage Tags through the tag filter and the value filters in one
 * setFilters call.
 */
export function useValueFilters(
  filters: { tags: string[]; values: string[] },
  setFilters: (patch: { tags?: string[]; values?: string[] }) => void,
) {
  const valueFilters = valueFiltersOf(filters.values);
  const [limitHit, setLimitHit] = useState(false);

  const write = (next: TagValueFilter[], tags?: string[]) => {
    setLimitHit(false);
    const values = next.map(({ name, value }) => `${name}=${value}`);
    setFilters(tags ? { tags, values } : { values });
  };

  return {
    valueFilters,
    limitHit,
    add: (tag: string, value: string) => {
      const others = valueFilters.filter((f) => f.name !== tag);
      if (others.length >= MAX_VALUE_FILTERS) {
        setLimitHit(true);
        return;
      }
      write([...others, { name: tag, value }]);
    },
    remove: (tag: string) => write(valueFilters.filter((f) => f.name !== tag)),
    renameTag: (oldName: string, newName: string) =>
      write(
        valueFilters.map((f) =>
          f.name === oldName ? { ...f, name: newName } : f,
        ),
        filters.tags.map((t) => (t === oldName ? newName : t)),
      ),
    removeTag: (tag: string) =>
      write(
        valueFilters.filter((f) => f.name !== tag),
        filters.tags.filter((t) => t !== tag),
      ),
    clear: () => {
      setLimitHit(false);
      setFilters({ tags: [], values: [] });
    },
  };
}

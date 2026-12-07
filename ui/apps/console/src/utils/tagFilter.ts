/** MapFilterTags applies a change to the tag list a page filters by. */
export type MapFilterTags = (fn: (tags: string[]) => string[]) => void;

/** TagFilterActions are the edits a list page makes to the tags it filters by. */
export interface TagFilterActions {
  add: (tag: string) => void;
  remove: (tag: string) => void;
  clear: () => void;
  rename: (oldName: string, newName: string) => void;
}

/**
 * tagFilterActions builds the tag filter edits on top of mapTags. add ignores a tag already in
 * the filter, and rename leaves the filter unchanged when oldName is not in it.
 */
export function tagFilterActions(mapTags: MapFilterTags): TagFilterActions {
  return {
    add: (tag) =>
      mapTags((tags) => (tags.includes(tag) ? tags : [...tags, tag])),
    remove: (tag) => mapTags((tags) => tags.filter((t) => t !== tag)),
    clear: () => mapTags(() => []),
    rename: (oldName, newName) =>
      mapTags((tags) => tags.map((t) => (t === oldName ? newName : t))),
  };
}

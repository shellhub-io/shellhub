import { useQueries } from "@tanstack/react-query";
import { getTags, getTagsQueryKey } from "@/client";
import { paginatedQueryOptions } from "@/api/pagination";
import { useTags } from "@/hooks/useTagRequests";
import {
  countedTagColumns,
  MAX_TAG_COLUMNS,
  useDeviceColumns,
} from "@/stores/deviceColumnsStore";
import { tagField } from "@/utils/deviceTags";
import { isSystemTag } from "@/utils/systemTags";
import { propertyFilter, toBase64Json } from "@/utils/encoding";

/**
 * The tag columns the Devices list shows: the ones picked in the column menu, less those naming a
 * deleted tag. A system tag's column always stays, since no one deletes a system tag. A column
 * whose tag is missing from the cached first page of tags drops out only when a lookup of its name
 * finds no tag, since a tag created after that page was read is missing from it too. Each such
 * column makes one small request. show adds a column; when it adds a user tag and MAX_TAG_COLUMNS
 * user tags are stored, it first drops the stored ones no longer shown, so a deleted tag's column
 * does not hold a slot. hide removes a column and, when the list is sorted by it, calls
 * onSortedColumnHidden. rename moves a column to a renamed tag.
 */
export function useShownTagColumns(
  sortBy: string,
  onSortedColumnHidden: () => void,
) {
  const columns = useDeviceColumns();
  const { tags: vocabulary } = useTags();
  const vocabularyNames = vocabulary.map((t) => t.name);
  const missing = columns.columns.filter(
    (tag) => !isSystemTag(tag) && !vocabularyNames.includes(tag),
  );
  const lookups = useQueries({
    queries: missing.map((tag) =>
      paginatedQueryOptions(getTags, getTagsQueryKey, {
        query: {
          page: 1,
          per_page: 1,
          filter: toBase64Json([propertyFilter("name", "eq", tag)]),
        },
      }),
    ),
  });
  const deleted = missing.filter((_, i) => lookups[i]?.data?.totalCount === 0);

  const shown = columns.columns.filter((tag) => !deleted.includes(tag));

  return {
    rename: columns.rename,
    shown,
    show: (tag: string) => {
      if (
        !isSystemTag(tag) &&
        countedTagColumns(columns.columns) >= MAX_TAG_COLUMNS
      )
        for (const gone of columns.columns.filter((t) => !shown.includes(t)))
          columns.hide(gone);
      columns.show(tag);
    },
    hide: (tag: string) => {
      if (sortBy === tagField(tag)) onSortedColumnHidden();
      columns.hide(tag);
    },
  };
}

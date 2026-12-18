import { useQuery } from "@tanstack/react-query";
import { createTag, getTags, getTagsQueryKey } from "@/client";
import { isSdkError } from "@/api/errors";
import { paginatedQueryOptions } from "@/api/pagination";
import { operatorFilter, propertyFilter, toBase64Json } from "@/utils/encoding";
import { DEVICE_LABEL_PREFIX, isDeviceLabelTag } from "@/utils/systemTags";
import { tagNameProblem } from "@/utils/tagName";

function firstHundredTags(filter: unknown[]) {
  return paginatedQueryOptions(getTags, getTagsQueryKey, {
    query: { page: 1, per_page: 100, filter: toBase64Json(filter) },
  });
}

/**
 * The namespace's first hundred user tags, for populating filters and pickers rather than paging
 * through. System tags are left out: no user attaches them or selects devices by them. With
 * withDeviceLabels, the first hundred labels devices report, named under DEVICE_LABEL_PREFIX, come
 * after them from a read of their own, so labels never take a user tag's place. Set it only for a
 * picker that shows tags, such as a column picker, never for one that attaches tags or selects
 * devices by them. Empty while loading and when a request fails. isComplete is true once the reads
 * returned every tag asked for, so a name missing from tags is not one; it stays false while
 * loading and when a request fails.
 */
export function useTags({ withDeviceLabels = false } = {}) {
  const user = useQuery(
    firstHundredTags([propertyFilter("system", "bool", false)]),
  );
  const labels = useQuery({
    ...firstHundredTags([
      operatorFilter("and"),
      propertyFilter("system", "bool", true),
      propertyFilter("name", "contains", DEVICE_LABEL_PREFIX),
    ]),
    enabled: withDeviceLabels,
  });

  const complete = (data: typeof user.data) =>
    !!data && data.data.length >= data.totalCount;
  const tags = [
    ...(user.data?.data ?? []),
    ...(withDeviceLabels
      ? (labels.data?.data ?? []).filter((tag) => isDeviceLabelTag(tag.name))
      : []),
  ];
  const isLoading = user.isLoading || (withDeviceLabels && labels.isLoading);
  const isComplete =
    complete(user.data) && (!withDeviceLabels || complete(labels.data));

  return { tags, isLoading, isComplete };
}

/**
 * Creates the tag unless it already exists, so it can be pushed to a device or container next.
 * Rethrows every other failure. A name that cannot be a new tag's, such as one over 64 characters
 * from before that rule, is not created: the push that follows resolves it as an existing tag or
 * fails.
 */
export async function ensureTag(name: string): Promise<void> {
  if (tagNameProblem(name)) return;
  try {
    await createTag({ body: { name }, throwOnError: true });
  } catch (e) {
    if (!isSdkError(e) || e.status !== 409) throw e;
  }
}

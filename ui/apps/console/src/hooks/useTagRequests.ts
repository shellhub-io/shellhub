import { useQuery } from "@tanstack/react-query";
import { createTag, getTags, getTagsQueryKey } from "@/client";
import { isSdkError } from "@/api/errors";
import { paginatedQueryOptions } from "@/api/pagination";
import { tagNameProblem } from "@/utils/tagName";

/**
 * The namespace's first hundred tags, for populating filters rather than paging through. Empty
 * while loading and when the request fails. isComplete is true once a read returned every tag, so
 * a name missing from tags is not a tag; it stays false while loading and when the request fails.
 */
export function useTags() {
  const { data, isLoading } = useQuery(
    paginatedQueryOptions(getTags, getTagsQueryKey, {
      query: { page: 1, per_page: 100 },
    }),
  );

  const tags = data?.data ?? [];

  return {
    tags,
    isLoading,
    isComplete: !!data && tags.length >= data.totalCount,
  };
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

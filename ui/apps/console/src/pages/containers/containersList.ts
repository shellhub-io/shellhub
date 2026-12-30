import { paginatedQueryOptions } from "@/api/pagination";
import {
  getContainers,
  getContainersQueryKey,
  type GetContainersData,
} from "@/client";
import type { SegmentedTab } from "@/components/common/SegmentedTabs";
import { propertyFilter, toBase64Json } from "@/utils/encoding";
import { PER_PAGE } from "@/utils/pagination";

const STATUSES = ["accepted", "pending", "rejected"] as const;

/** A status the containers list can be narrowed to. */
export type ContainerListStatus = (typeof STATUSES)[number];

/** What the containers list keeps in the URL. */
export type ContainersParams = {
  page: number;
  search: string;
  status: ContainerListStatus;
  tags: string[];
};

/** The containers list as it opens: the accepted ones, unfiltered. */
export const CONTAINERS_DEFAULTS: ContainersParams = {
  page: 1,
  search: "",
  status: "accepted",
  tags: [],
};

/** The values the URL may give; any other falls back to the default. */
export const CONTAINERS_CONSTRAINTS = { status: STATUSES } as const;

/** The status filter's choices, in order. */
export const CONTAINER_STATUS_TABS: SegmentedTab<ContainerListStatus>[] = [
  { label: "Accepted", value: "accepted" },
  { label: "Pending", value: "pending" },
  { label: "Rejected", value: "rejected" },
];

function nameAndTagsFilter(search: string, tags: string[]): string {
  const filters: Record<string, unknown>[] = [];
  if (search) {
    filters.push(propertyFilter("name", "contains", search));
  }
  if (tags.length > 0) {
    if (search) filters.push({ type: "operator", params: { name: "and" } });
    filters.push(propertyFilter("tags.name", "contains", tags));
  }
  return toBase64Json(filters);
}

/**
 * Query options for a page of the namespace's containers with one status, narrowed by name and
 * tags. They come last seen first unless a sort is given.
 */
export function containersQueryOptions(
  { page, search, status, tags }: ContainersParams,
  {
    sortBy = "last_seen",
    orderBy = "desc",
  }: {
    sortBy?: NonNullable<GetContainersData["query"]>["sort_by"];
    orderBy?: "asc" | "desc";
  } = {},
) {
  return paginatedQueryOptions(getContainers, getContainersQueryKey, {
    query: {
      page,
      per_page: PER_PAGE,
      sort_by: sortBy,
      order_by: orderBy,
      status,
      ...(search || tags.length > 0
        ? { filter: nameAndTagsFilter(search, tags) }
        : {}),
    },
  });
}

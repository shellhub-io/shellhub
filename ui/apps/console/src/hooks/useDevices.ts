import { keepPreviousData, useQueries, useQuery } from "@tanstack/react-query";
import {
  getDevices as getDevicesSdk,
  getDevicesQueryKey,
  type GetDevicesData,
  type DeviceStatus,
  type Device as GeneratedDevice,
} from "../client";
import { paginatedQueryFn, type PaginatedResult } from "../api/pagination";
import { PER_PAGE } from "@/utils/pagination";
import {
  groupFilter,
  operatorFilter,
  orJoined,
  propertyFilter,
  toBase64Json,
} from "@/utils/encoding";
import { normalizeDeviceTags, tagField } from "@/utils/deviceTags";

export type { TaggedDevice as NormalizedDevice } from "@/utils/deviceTags";

/** A tag the device list requires to hold a value. */
export interface TagValueFilter {
  name: string;
  value: string;
}

/**
 * The most value filters buildFilter takes. The API refuses a filter of more than 8 nodes, and a
 * search with tags takes 6 of them: the search group and the 3 nodes in it, an and, and the tag
 * filter. Each value filter is one more node.
 */
export const MAX_VALUE_FILTERS = 2;

/**
 * Builds the device list filter the API expects: a device matches when its name or one of its tag
 * values contains the search, it has every chosen tag, and each tag in values holds its value. An
 * empty search, tag list or value list drops out. values past MAX_VALUE_FILTERS make a filter the
 * API refuses.
 */
export function buildFilter(
  search: string,
  tags: string[],
  values: TagValueFilter[] = [],
): string {
  const requirements = [
    ...(tags.length > 0 ? [propertyFilter("tags.name", "contains", tags)] : []),
    ...values.map(({ name, value }) =>
      propertyFilter(tagField(name), "eq", value),
    ),
  ];
  const searchConditions = orJoined([
    propertyFilter("name", "contains", search),
    propertyFilter("tags.value", "contains", search),
  ]);

  if (!search) {
    const [first, ...rest] = requirements;
    if (!first) return toBase64Json([]);
    return toBase64Json(
      rest.length > 0 ? [first, operatorFilter("and"), ...rest] : [first],
    );
  }
  if (requirements.length === 0) return toBase64Json(searchConditions);

  return toBase64Json([
    groupFilter(...searchConditions),
    operatorFilter("and"),
    ...requirements,
  ]);
}

interface DevicesQueryParams {
  page?: number;
  perPage?: number;
  status?: DeviceStatus | "";
  search?: string;
  filterTags?: string[];
  filterValues?: TagValueFilter[];
  sortBy?: NonNullable<GetDevicesData["query"]>["sort_by"];
  orderBy?: "asc" | "desc";
}

interface UseDevicesParams extends DevicesQueryParams {
  enabled?: boolean;
  keepPreviousPage?: boolean;
  refetchInterval?:
    | number
    | false
    | ((page?: PaginatedResult<GeneratedDevice>) => number | false);
}

function normalizePage(page: PaginatedResult<GeneratedDevice>) {
  return { ...page, data: page.data.map(normalizeDeviceTags) };
}

/**
 * Query options for a page of the namespace's devices, filtered by status, search, tags and tag
 * values, with each device's tags normalized.
 */
export function devicesQueryOptions({
  page = 1,
  perPage = PER_PAGE,
  status = "",
  search = "",
  filterTags = [],
  filterValues = [],
  sortBy = "last_seen",
  orderBy = "desc",
}: DevicesQueryParams = {}) {
  const query: GetDevicesData["query"] = { page, per_page: perPage };
  if (status) query.status = status;
  if (search || filterTags.length > 0 || filterValues.length > 0)
    query.filter = buildFilter(search, filterTags, filterValues);
  query.sort_by = sortBy;
  query.order_by = orderBy;

  const options = { query };

  return {
    queryKey: getDevicesQueryKey(options),
    queryFn: paginatedQueryFn(getDevicesSdk, options),
    select: normalizePage,
  };
}

/**
 * A page of the namespace's devices, filtered by status, search and tags. refetchInterval keeps it
 * polling, and as a function it gets the latest page and returns false to stop. With
 * keepPreviousPage, devices and totalCount stay the previous page's while new params load, and
 * isPlaceholderData is true meanwhile; without it they are empty until the new page arrives.
 */
export function useDevices({
  enabled = true,
  keepPreviousPage = false,
  refetchInterval = false,
  ...params
}: UseDevicesParams = {}) {
  const result = useQuery({
    ...devicesQueryOptions(params),
    enabled,
    placeholderData: keepPreviousPage ? keepPreviousData : undefined,
    refetchInterval:
      typeof refetchInterval === "function"
        ? (query) => refetchInterval(query.state.data)
        : refetchInterval,
  });

  return {
    devices: result.data?.data ?? [],
    totalCount: result.data?.totalCount ?? 0,
    isLoading: result.isLoading,
    isPlaceholderData: result.isPlaceholderData,
    error: result.error,
    refetch: result.refetch,
  };
}

function unverifiedDevicesOptions(status: "accepted" | "pending") {
  return {
    query: {
      page: 1,
      per_page: 1,
      status,
      filter: toBase64Json([propertyFilter("key_verified", "bool", false)]),
    },
  };
}

/**
 * How many accepted or pending devices have an agent that never signed a server challenge with
 * its device key, and so stop connecting once the namespace enforces device signatures. It reads
 * the totals of one-device pages rather than the devices. count is undefined until both totals
 * have been read once; after that it keeps the last totals, while disabled and after a failed
 * read too. isLoading is true while either total is being read, the first time or again, so a
 * caller that waits for it never acts on a stale count.
 */
export function useUnverifiedDeviceCount({ enabled = true } = {}) {
  const results = useQueries({
    queries: (["accepted", "pending"] as const).map((status) => {
      const options = unverifiedDevicesOptions(status);
      return {
        queryKey: getDevicesQueryKey(options),
        queryFn: paginatedQueryFn(getDevicesSdk, options),
        enabled,
      };
    }),
  });

  const counts = results.map((result) => result.data?.totalCount);

  return {
    count: counts.some((count) => count === undefined)
      ? undefined
      : counts.reduce<number>((sum, count) => sum + (count ?? 0), 0),
    isLoading: results.some((result) => result.isFetching),
    error: results.find((result) => result.error)?.error ?? null,
  };
}

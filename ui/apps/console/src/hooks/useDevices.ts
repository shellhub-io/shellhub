import { keepPreviousData, useQueries, useQuery } from "@tanstack/react-query";
import { normalizeDeviceTags } from "@/utils/deviceTags";
import {
  groupFilter,
  operatorFilter,
  orJoined,
  propertyFilter,
  toBase64Json,
} from "@/utils/encoding";
import { PER_PAGE } from "@/utils/pagination";
import { paginatedQueryFn, type PaginatedResult } from "../api/pagination";
import {
  getDevices as getDevicesSdk,
  getDevicesQueryKey,
  type GetDevicesData,
  type DeviceStatus,
  type Device as GeneratedDevice,
} from "../client";

export type { TaggedDevice as NormalizedDevice } from "@/utils/deviceTags";

/**
 * Builds the device list filter the API expects: a device matches when its name or custom fields
 * contain the search and it has every chosen tag. An empty search or an empty tag list drops out.
 */
export function buildFilter(search: string, tags: string[]): string {
  const tagCondition = propertyFilter("tags.name", "contains", tags);
  const searchConditions = orJoined([
    propertyFilter("name", "contains", search),
    propertyFilter("custom_fields", "contains", search),
  ]);

  if (!search) return toBase64Json(tags.length > 0 ? [tagCondition] : []);
  if (tags.length === 0) return toBase64Json(searchConditions);

  return toBase64Json([
    groupFilter(...searchConditions),
    operatorFilter("and"),
    tagCondition,
  ]);
}

interface DevicesQueryParams {
  page?: number;
  perPage?: number;
  status?: DeviceStatus | "";
  search?: string;
  filterTags?: string[];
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
 * Query options for a page of the namespace's devices, filtered by status, search and tags, with
 * each device's tags normalized.
 */
export function devicesQueryOptions({
  page = 1,
  perPage = PER_PAGE,
  status = "",
  search = "",
  filterTags = [],
  sortBy = "last_seen",
  orderBy = "desc",
}: DevicesQueryParams = {}) {
  const query: GetDevicesData["query"] = { page, per_page: perPage };
  if (status) query.status = status;
  if (search || filterTags.length > 0)
    query.filter = buildFilter(search, filterTags);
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

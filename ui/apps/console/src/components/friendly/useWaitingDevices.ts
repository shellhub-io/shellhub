import { useDevices } from "@/hooks/useDevices";
import { useHasPermission } from "@/hooks/useHasPermission";

const REFRESH_MS = 30_000;

const ORDER = {
  newest: { sortBy: "created_at", orderBy: "desc" },
  oldest: { sortBy: "created_at", orderBy: "asc" },
  name: { sortBy: "name", orderBy: "asc" },
} as const;

/**
 * The orders the waiting devices can be read in: by when they asked, or by name.
 */
export type WaitingSort = keyof typeof ORDER;

/**
 * The most waiting devices useWaitingDevices reads at once.
 */
export const WAITING_PER_PAGE = 100;

/**
 * A page of the devices waiting to join the namespace, whichever way they came, newest first unless
 * sorted otherwise, with totalCount for all of them, or for those whose name or custom fields
 * contain search. Nothing is read for a member who may not accept devices. refetchInterval is how
 * often it is read again, every half minute unless given.
 */
export function useWaitingDevices({
  page = 1,
  search = "",
  sort = "newest",
  refetchInterval = REFRESH_MS,
}: {
  page?: number;
  search?: string;
  sort?: WaitingSort;
  refetchInterval?: number;
} = {}) {
  const allowed = useHasPermission("DeviceStatusUpdate");

  return useDevices({
    status: "pending",
    page,
    search,
    perPage: WAITING_PER_PAGE,
    ...ORDER[sort],
    enabled: allowed,
    refetchInterval,
    keepPreviousPage: true,
  });
}

/**
 * How many devices wait to join the namespace, the same total useWaitingDevices gives without a
 * search, read without the devices. Zero for a member who may not accept devices.
 */
export function useWaitingCount(): number {
  const allowed = useHasPermission("DeviceStatusUpdate");

  return useDevices({
    status: "pending",
    perPage: 1,
    sortBy: "created_at",
    enabled: allowed,
    refetchInterval: REFRESH_MS,
  }).totalCount;
}

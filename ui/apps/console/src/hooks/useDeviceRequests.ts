import { useMutation, useQuery } from "@tanstack/react-query";
import {
  acceptDeviceMutation,
  getDeviceLocations,
  getDeviceLocationsQueryKey,
  getDeviceOptions,
  pullTagFromDeviceMutation,
  pushTagToDevice,
  setDeviceTag,
  updateDeviceMutation,
  type Device,
} from "@/client";
import { ensureTag } from "@/hooks/useTagRequests";
import {
  useInvalidateByIds,
  DEVICE_ROW_QUERIES,
  DEVICE_STATUS_QUERIES,
} from "@/hooks/useInvalidateQueries";
import type { GeoIPSource } from "@/types/geoip";

/**
 * One device by UID. Idle until a UID is given. refetchInterval keeps it polling, and as a function
 * it gets the latest device and returns false to stop.
 */
export function useDevice(
  uid: string,
  {
    refetchInterval = false,
  }: {
    refetchInterval?: number | false | ((device?: Device) => number | false);
  } = {},
) {
  const result = useQuery({
    ...getDeviceOptions({ path: { uid } }),
    enabled: !!uid,
    refetchInterval:
      typeof refetchInterval === "function"
        ? (query) => refetchInterval(query.state.data)
        : refetchInterval,
  });

  return {
    device: result.data ?? null,
    isLoading: result.isLoading,
    error: result.error,
  };
}

const DEVICE_LOCATIONS_REFRESH_MS = 30_000;

function geoipSourceOf(response: Response): GeoIPSource | undefined {
  const source = response.headers.get("X-GeoIP-Source");

  return source === "dbip" || source === "maxmind" ? source : undefined;
}

/**
 * The namespace's accepted devices counted by position, refreshed every thirty seconds so the
 * online counts follow the fleet, and the GeoIP database the server placed them with, which the
 * map credits. locations is empty and source undefined until the first read succeeds. A failed
 * read keeps the last successful locations and source and sets error, so a caller that must not
 * act on stale positions checks error, not only locations. source is also undefined when the
 * server names no database. read is true while a successful read is cached: false while the first
 * read waits for the network or after it fails, when isLoading is false, and again after entering
 * another namespace drops the cache, until that namespace's first read succeeds.
 */
export function useDeviceLocations() {
  const result = useQuery({
    queryKey: getDeviceLocationsQueryKey(),
    queryFn: async ({ signal }) => {
      const { data, response } = await getDeviceLocations({
        signal,
        throwOnError: true,
      });

      return { locations: data, source: geoipSourceOf(response) };
    },
    refetchInterval: DEVICE_LOCATIONS_REFRESH_MS,
  });

  return {
    locations: result.data?.locations ?? [],
    source: result.data?.source,
    isLoading: result.isLoading,
    read: result.data !== undefined,
    error: result.error,
  };
}

/**
 * Accepts a pending device and refreshes every query a status change moves
 * (DEVICE_STATUS_QUERIES).
 */
export function useAcceptDevice() {
  const invalidate = useInvalidateByIds(...DEVICE_STATUS_QUERIES);
  return useMutation({
    ...acceptDeviceMutation(),
    onSuccess: invalidate,
  });
}

/**
 * Renames a device and refreshes every query that shows it (DEVICE_ROW_QUERIES).
 */
export function useRenameDevice() {
  const invalidate = useInvalidateByIds(...DEVICE_ROW_QUERIES);
  return useMutation({
    ...updateDeviceMutation(),
    onSuccess: invalidate,
  });
}

/**
 * Tags a device, creating the tag first when it does not exist yet and its name can be a new
 * tag's (see ensureTag). Rejects with the SDK error when creating the tag fails other than as a
 * duplicate, and when the push fails: 400 for a name no tag can hold, 404 when the device or the
 * tag does not exist, 403 without permission, at the device's tag limit or for a device selector
 * out of reach, 401 without a valid session, and 500 on a server failure. A network failure
 * rejects with the fetch error as thrown.
 */
export function useAddDeviceTag() {
  const invalidate = useInvalidateByIds(...DEVICE_ROW_QUERIES, "getTags");
  return useMutation({
    mutationFn: async (options: { path: { uid: string; name: string } }) => {
      await ensureTag(options.path.name);
      return pushTagToDevice({ ...options, throwOnError: true });
    },
    onSuccess: invalidate,
  });
}

/**
 * Sets the value a tag holds on a device, tagging the device first when it does not carry the tag.
 * For a value, the tag is created first when it does not exist yet and its name can be a new tag's
 * (see ensureTag); a null value creates nothing and keeps the tag as a plain label. Other devices
 * keep their values. Rejects with the SDK error when creating the tag fails other than as a
 * duplicate, and when the write fails: 400 for a name no tag can hold or a value past its bound,
 * 404 when the device or the tag does not exist (always for a null value on a missing tag), 403
 * without permission, at the device's tag limit or for a device selector out of reach, 401
 * without a valid session, and 500 on a server failure. The write answers 404 also when the server
 * fails to look the tag up. A network failure rejects with the fetch error as thrown.
 */
export function useSetDeviceTagValue() {
  const invalidate = useInvalidateByIds(...DEVICE_ROW_QUERIES, "getTags");
  return useMutation({
    mutationFn: async ({
      path,
      value,
    }: {
      path: { uid: string; name: string };
      value: string | null;
    }) => {
      if (value !== null) await ensureTag(path.name);
      return setDeviceTag({ path, body: { value }, throwOnError: true });
    },
    onSuccess: invalidate,
  });
}

/**
 * Removes a tag from a device. The tag survives on anything else carrying it.
 */
export function useRemoveDeviceTag() {
  const invalidate = useInvalidateByIds(...DEVICE_ROW_QUERIES);
  return useMutation({
    ...pullTagFromDeviceMutation(),
    onSuccess: invalidate,
  });
}

import { useQuery } from "@tanstack/react-query";
import { listHostsOptions } from "@/client";

/** How often a list of what the agents report is read again while it is open. */
export const CONTAINERS_REFRESH_MS = 10_000;

/**
 * The namespace's devices with Docker, by name. It does not retry a failed read. It reads again at
 * refetchInterval when one is given, and as every query does on window focus and on a mount after the
 * last read went stale.
 */
export function useContainerHosts({
  enabled = true,
  refetchInterval,
}: { enabled?: boolean; refetchInterval?: number } = {}) {
  return useQuery({
    ...listHostsOptions(),
    enabled,
    retry: false,
    refetchInterval,
  });
}

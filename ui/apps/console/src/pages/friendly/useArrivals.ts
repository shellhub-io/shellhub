import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { devicesQueryOptions, type NormalizedDevice } from "@/hooks/useDevices";

const POLL_MS = 3000;
const WATCHED = 20;

function createdAt(device: NormalizedDevice): number {
  return new Date(device.created_at).getTime();
}

function useNewest(status: "accepted" | "pending") {
  const { data, isFetchedAfterMount, isError } = useQuery({
    ...devicesQueryOptions({
      status,
      perPage: WATCHED,
      sortBy: "created_at",
      orderBy: "desc",
    }),
    refetchInterval: POLL_MS,
  });
  const devices = data?.data ?? [];
  const [since, setSince] = useState<number | null>(null);

  if (since === null && isFetchedAfterMount && data)
    setSince(Math.max(0, ...devices.map(createdAt)));

  return {
    arrived:
      since === null
        ? []
        : devices.filter((device) => createdAt(device) > since),
    failed: isError,
  };
}

/**
 * The devices that registered with the namespace since the caller mounted, newest first: joined
 * holds the accepted ones and waiting those pending approval. They are told from the devices
 * already there by the server's creation date alone, so the browser's clock does not matter and a
 * removed device brings no old one back as new. Both lists are read every three seconds, and at
 * most the twenty newest of each are seen. failed is true while the last read of either failed.
 */
export function useArrivals() {
  const accepted = useNewest("accepted");
  const pending = useNewest("pending");

  return {
    joined: accepted.arrived,
    waiting: pending.arrived,
    failed: accepted.failed || pending.failed,
  };
}

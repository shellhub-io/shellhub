import { useInfiniteQuery } from "@tanstack/react-query";
import { getDevices, getDevicesQueryKey } from "@/client";
import { useLoadOnReach } from "@/hooks/useLoadOnReach";
import { toBase64Json } from "@/utils/encoding";
import { boundsFilter, type MapArea } from "./mapModel";

const PAGE_SIZE = 100;

/**
 * The accepted devices inside area, read a page at a time by cursor. The next page is read when the
 * element given sentinel is reached inside the scrolling element that scrollRoot selects.
 */
export function useAreaDevices(area: MapArea, scrollRoot: string) {
  const filter = toBase64Json(boundsFilter(area.bounds));
  const query = { status: "accepted" as const, filter };

  const {
    data,
    isLoading,
    isPending,
    error,
    fetchNextPage,
    hasNextPage,
    isFetchingNextPage,
  } = useInfiniteQuery({
    queryKey: [...getDevicesQueryKey({ query }), "cursor"],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) => {
      const { data: devices, response } = await getDevices({
        query: {
          ...query,
          "page[size]": PAGE_SIZE,
          ...(pageParam ? { "page[after]": pageParam } : {}),
        },
        signal,
        throwOnError: true,
      });

      return {
        devices,
        next: response.headers.get("X-Next-Cursor") ?? undefined,
      };
    },
    getNextPageParam: (last) => last.next,
  });

  const sentinel = useLoadOnReach(
    () => {
      if (!isFetchingNextPage) void fetchNextPage();
    },
    Boolean(hasNextPage),
    scrollRoot,
  );

  return {
    devices: data?.pages.flatMap((page) => page.devices) ?? [],
    firstPage: data?.pages[0].devices,
    isLoading,
    isPending,
    isFetchingNextPage,
    error,
    sentinel,
  };
}

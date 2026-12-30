import { useQuery } from "@tanstack/react-query";
import { listContainers, listHosts, type Container } from "@/client";
import type { DeviceChoice } from "@/components/policies/DevicesField";

const PAGE = 100;
const MAX_PAGES = 10;

async function readContainers(): Promise<Container[]> {
  const containers: Container[] = [];
  for (let page = 1; page <= MAX_PAGES; page++) {
    const { data } = await listContainers({
      query: { page, per_page: PAGE },
      throwOnError: true,
    });
    containers.push(...data);
    if (data.length < PAGE) break;
  }
  return containers;
}

async function readHostTags(): Promise<Map<string, string[]>> {
  const { data } = await listHosts({ throwOnError: true });
  return new Map(data.map((host) => [host.device_uid, host.tags]));
}

/**
 * The containers on the hosts, out of the namespace's first thousand, to show what labels exist and
 * what a policy would cover. failed says they could not be read, and isCut that there may be more.
 */
export function useVisibleContainers(enabled: boolean, hosts: DeviceChoice) {
  const { data, isLoading, isError } = useQuery({
    queryKey: ["visible-containers"],
    queryFn: async () => {
      const [containers, tagsOf] = await Promise.all([
        readContainers(),
        readHostTags(),
      ]);
      return { containers, tagsOf };
    },
    enabled,
    retry: false,
    gcTime: 0,
  });

  const all = data?.containers ?? [];
  const containers = hosts.all
    ? all
    : all.filter(({ device_uid: uid }) =>
        data?.tagsOf.get(uid)?.some((tag) => hosts.tags.includes(tag)),
      );

  return {
    containers,
    isLoading,
    failed: isError,
    isCut: all.length === PAGE * MAX_PAGES,
  };
}

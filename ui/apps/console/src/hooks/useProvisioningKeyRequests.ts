import { useMutation, useQuery } from "@tanstack/react-query";
import {
  provisioningKeyGetOptions,
  provisioningKeyList,
  provisioningKeyListQueryKey,
  provisioningKeyRevealOptions,
  provisioningKeyUpdateMutation,
} from "@/client";
import { paginatedQueryOptions } from "@/api/pagination";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";

/**
 * The namespace's first hundred provisioning keys, newest first, for finding a key by its id.
 * Empty while loading, when the request fails, and while enabled is false, which asks for nothing.
 * The keys carry no allowed identities; useProvisioningKey reads those.
 */
export function useProvisioningKeys({
  enabled = true,
}: { enabled?: boolean } = {}) {
  const { data, isLoading } = useQuery({
    ...paginatedQueryOptions(provisioningKeyList, provisioningKeyListQueryKey, {
      query: {
        page: 1,
        per_page: 100,
        sort_by: "created_at",
        order_by: "desc",
      },
    }),
    enabled,
  });

  return { provisioningKeys: data?.data ?? [], isLoading };
}

/**
 * useProvisioningKey reads a single provisioning key together with its allowed identities, which
 * the key list omits. The query runs only once a key is named and enabled is true, and it refetches
 * each time it is enabled, since another admin may have changed the key. provisioningKey is null
 * until the key first arrives and while nothing is asked for; a failed refetch keeps the key it
 * read before. updatedAt is when the key last arrived from the server, 0 before it ever did. error
 * is the last request's error while no request runs, and null while one does or after a success.
 */
export function useProvisioningKey(name: string | null, enabled: boolean) {
  const result = useQuery({
    ...provisioningKeyGetOptions({ path: { key: name ?? "" } }),
    enabled: !!name && enabled,
    staleTime: 0,
  });

  return {
    provisioningKey: result.data ?? null,
    updatedAt: result.dataUpdatedAt,
    error: result.isFetching ? null : result.error,
  };
}

/**
 * Updates a provisioning key's name or limits. The key itself is not re-issued.
 */
export function useUpdateProvisioningKey() {
  const invalidate = useInvalidateByIds(
    "provisioningKeyList",
    "provisioningKeyGet",
  );
  return useMutation({
    ...provisioningKeyUpdateMutation(),
    onSuccess: invalidate,
  });
}

/**
 * A provisioning key's plaintext, fetched on demand. Nothing loads with the key list: the query
 * fires only once a key is named and the caller opts in with enabled, so the secret is decrypted
 * for an open install command or an explicit Show, and dropped from cache as soon as nothing
 * reads it.
 */
export function useRevealProvisioningKey(name: string | null, enabled = true) {
  const result = useQuery({
    ...provisioningKeyRevealOptions({ path: { key: name ?? "" } }),
    enabled: !!name && enabled,
    gcTime: 0,
  });

  return {
    key: result.data?.key ?? "",
    isLoading: result.isLoading,
    error: result.error,
  };
}

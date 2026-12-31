import { useMutation, useQuery } from "@tanstack/react-query";
import { paginatedQueryOptions } from "@/api/pagination";
import {
  apiKeyCreateMutation,
  apiKeyDeleteMutation,
  apiKeyList,
  apiKeyListQueryKey,
  apiKeyUpdateMutation,
} from "@/client";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";

/**
 * The namespace's first hundred API keys, newest first, for naming a key by its id. Empty while
 * loading and when the request fails.
 */
export function useApiKeys() {
  const { data } = useQuery(
    paginatedQueryOptions(apiKeyList, apiKeyListQueryKey, {
      query: {
        page: 1,
        per_page: 100,
        sort_by: "created_at",
        order_by: "desc",
      },
    }),
  );

  return data?.data ?? [];
}

/**
 * Creates an API key and refreshes every API key list once it exists.
 */
export function useCreateApiKey() {
  const invalidateKeys = useInvalidateByIds("apiKeyList");

  return useMutation({ ...apiKeyCreateMutation(), onSuccess: invalidateKeys });
}

/**
 * Changes an API key's name or role and refreshes every API key list once it is saved.
 */
export function useUpdateApiKey() {
  const invalidateKeys = useInvalidateByIds("apiKeyList");

  return useMutation({ ...apiKeyUpdateMutation(), onSuccess: invalidateKeys });
}

/**
 * Deletes an API key by name and refreshes every API key list once it is gone.
 */
export function useDeleteApiKey() {
  const invalidateKeys = useInvalidateByIds("apiKeyList");

  return useMutation({ ...apiKeyDeleteMutation(), onSuccess: invalidateKeys });
}

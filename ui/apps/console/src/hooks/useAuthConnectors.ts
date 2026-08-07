import { useQuery } from "@tanstack/react-query";
import { listAuthConnectorsOptions } from "@/client/@tanstack/react-query.gen";

/**
 * The identity providers the server offers for sign-in, fetched without a session. A failed fetch
 * yields an empty list and is not retried, so the local form stays usable on the instances with no
 * provider configured.
 */
export function useAuthConnectors(enabled = true) {
  const result = useQuery({
    ...listAuthConnectorsOptions(),
    enabled,
    staleTime: 5 * 60 * 1000,
    retry: false,
    refetchOnWindowFocus: false,
  });

  return {
    connectors: result.data ?? [],
    isLoading: result.isLoading,
  };
}

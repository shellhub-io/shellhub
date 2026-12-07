import { useQuery } from "@tanstack/react-query";
import { getStatsOptions } from "@/client";
import { useAuthStore } from "@/stores/authStore";
import { adminQueryDefaults } from "@/hooks/adminQueryDefaults";

/**
 * Instance-wide counts for the admin dashboard and the device limit banner. Idle unless the
 * signed-in user is an instance admin: the banner renders in the app layout for every enterprise
 * user, and only an admin may read the stats.
 */
export function useAdminStats() {
  const isAdmin = useAuthStore((s) => s.isAdmin);

  const result = useQuery({
    ...getStatsOptions(),
    ...adminQueryDefaults,
    enabled: isAdmin,
  });

  return {
    stats: result.data,
    isLoading: result.isLoading,
    isError: result.isError,
    error: result.error,
  };
}

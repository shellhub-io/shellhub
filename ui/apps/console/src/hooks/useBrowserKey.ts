import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useAuthStore } from "@/stores/authStore";
import {
  browserKeyScope,
  persistBrowserKey,
  storedBrowserKeyFingerprint,
  type BrowserKey,
} from "@/utils/browserKey";
import { isAlreadyEnrolled } from "@/utils/sshIdentity";
import { useCreateSSHIdentity } from "./useSSHIdentityRequests";

const BROWSER_KEY_QUERY_KEY = ["browser-key"];

/**
 * The fingerprint of the SSH key this browser holds for the signed-in account,
 * or null when it holds none. It is what lets a list of browser identities say
 * which one belongs to the browser the person is actually sitting at — every
 * other one is a browser they would have to go back to.
 *
 * The read is local (IndexedDB), so it is cached for the session rather than
 * refetched: the key only changes when this tab enrolls one.
 */
export function useBrowserKeyFingerprint(): string | null {
  const tenant = useAuthStore((s) => s.tenant);
  const userId = useAuthStore((s) => s.userId);
  const scope = userId && tenant ? browserKeyScope(userId, tenant) : null;

  const { data } = useQuery({
    queryKey: BROWSER_KEY_QUERY_KEY.concat(scope ?? ""),
    queryFn: () => (scope ? storedBrowserKeyFingerprint(scope) : null),
    staleTime: Infinity,
  });

  return data ?? null;
}

/**
 * The fingerprint of the key this browser holds in each of the given namespaces for the signed-in
 * user, keyed by tenant; a namespace without one maps to null. Read locally, like
 * useBrowserKeyFingerprint, and invalidated with it.
 */
export function useBrowserKeyFingerprints(
  tenants: string[],
): Record<string, string | null> {
  const userId = useAuthStore((s) => s.userId);

  const { data } = useQuery({
    queryKey: BROWSER_KEY_QUERY_KEY.concat(userId ?? "", ...tenants),
    queryFn: async () =>
      Object.fromEntries(
        await Promise.all(
          tenants.map(
            async (tenant) =>
              [
                tenant,
                await storedBrowserKeyFingerprint(
                  browserKeyScope(userId ?? "", tenant),
                ),
              ] as const,
          ),
        ),
      ),
    enabled: !!userId && tenants.length > 0,
    staleTime: Infinity,
  });

  return data ?? {};
}

/** What is in the way when ensureBrowserKey answers null. */
export const NO_BROWSER_KEY =
  "This browser can't hold an SSH key. It needs Ed25519 in WebCrypto and IndexedDB, which private windows and older browsers often block.";

/**
 * Registers a key as an SSH identity of the signed-in user under the given name and keeps it in this
 * browser for the scope. A key the server already knows is kept too. It rejects with the API's error
 * when the server refuses the key, and then nothing is kept, and with the storage error when this browser
 * cannot keep the key, which the server has registered by then.
 */
export function useEnrollBrowserKey() {
  const createIdentity = useCreateSSHIdentity();
  const queryClient = useQueryClient();

  return async (scope: string, key: BrowserKey, name: string) => {
    try {
      await createIdentity.mutateAsync({
        body: { name, data: key.publicKeyLine, source: "browser" },
      });
    } catch (err: unknown) {
      if (!isAlreadyEnrolled(err)) throw err;
    }
    await persistBrowserKey(scope, key);
    await queryClient.invalidateQueries({ queryKey: BROWSER_KEY_QUERY_KEY });
  };
}

import { getProviderSignOut, type GetProviderSignOutResponse } from "@/client";
import { isWebUrl } from "@/utils/webUrl";

/**
 * The identity provider a session that came through one can also be signed out of, with the URL
 * that does it; null when the session did not come through a provider, when that provider has no
 * sign-out or one that is not an http or https URL, and when the server cannot say, so signing out
 * of ShellHub never waits on the provider.
 */
export async function providerSignOut(
  providerSignIn: boolean,
): Promise<GetProviderSignOutResponse | null> {
  if (!providerSignIn) return null;

  try {
    const { data } = await getProviderSignOut({ throwOnError: true });
    return data.url && isWebUrl(data.url)
      ? { provider: data.provider, url: data.url }
      : null;
  } catch {
    return null;
  }
}

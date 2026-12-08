import { switchProviderAccount } from "@/client";
import { clearPendingSsoLink } from "@/utils/navigation";

/**
 * Drops the sign-in or link an identity provider left for this browser and sends it to the
 * provider's sign-out, so the next sign-in asks who is signing in; when the server cannot say
 * where that is, the sign-in page tells the person to sign out of the provider by hand.
 */
export function leaveForAnotherAccount(): void {
  clearPendingSsoLink();
  void switchProviderAccount({ throwOnError: true })
    .then(({ data }) => window.location.assign(data.url))
    .catch(() => window.location.assign("/login?sso=switched&upstream=kept"));
}

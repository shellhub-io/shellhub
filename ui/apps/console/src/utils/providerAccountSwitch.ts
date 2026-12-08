import { switchProviderAccount } from "@/client";
import { clearPendingSsoLink } from "@/utils/navigation";
import { isWebUrl } from "@/utils/webUrl";

/**
 * Drops the sign-in or link an identity provider left for this browser and sends it to the
 * provider's sign-out, so the next sign-in asks who is signing in; when the server cannot say
 * where that is, or names a URL that is not http or https, the sign-in page tells the person to
 * sign out of the provider by hand.
 */
export function leaveForAnotherAccount(): void {
  clearPendingSsoLink();
  void switchProviderAccount({ throwOnError: true })
    .then(({ data }) => {
      if (!isWebUrl(data.url)) throw new Error("not a web URL");
      window.location.assign(data.url);
    })
    .catch(() => window.location.assign("/login?sso=switched&upstream=kept"));
}

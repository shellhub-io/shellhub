import { useEffect, useEffectEvent, useState } from "react";
import { getSamlAuthUrl } from "@/client";
import { clearPendingSsoLink, clearSignInReturn } from "@/utils/navigation";

/**
 * The sessionStorage key holding when this tab last started a SAML sign-in on the IdP's request.
 */
export const SSO_RESTART_KEY = "shellhub.ssoRestart";
const SSO_RESTART_WINDOW_MS = 2 * 60_000;

function restartedRecently() {
  const restartedAt = Number(sessionStorage.getItem(SSO_RESTART_KEY));
  return restartedAt > 0 && Date.now() - restartedAt < SSO_RESTART_WINDOW_MS;
}

async function startSamlSignIn() {
  clearPendingSsoLink();
  clearSignInReturn();
  const { data } = await getSamlAuthUrl({ throwOnError: true });
  window.location.replace(data.url);
}

/**
 * The sign-in page's SAML sign-in: start sends the browser to the IdP. With restart, where the
 * server sends a sign-in the IdP started on its own, it starts one by itself, unless this tab
 * started one within the last two minutes: then restartRefused is set instead, since the IdP keeps
 * sending sign-ins it was not asked for. A start that fails leaves the reason in error.
 */
export function useSamlSignIn(restart: boolean) {
  const [restartRefused] = useState(() => restart && restartedRecently());
  const [loading, setLoading] = useState(restart && !restartRefused);
  const [error, setError] = useState<string | null>(null);

  const fail = () => {
    sessionStorage.removeItem(SSO_RESTART_KEY);
    setError("Failed to retrieve SSO login URL. Please try again.");
    setLoading(false);
  };
  const onRestartFailed = useEffectEvent(fail);

  useEffect(() => {
    if (!restart) return;

    if (restartRefused) {
      sessionStorage.removeItem(SSO_RESTART_KEY);
      return;
    }

    sessionStorage.setItem(SSO_RESTART_KEY, String(Date.now()));
    startSamlSignIn().catch(() => onRestartFailed());
  }, [restart, restartRefused]);

  const start = () => {
    setLoading(true);
    startSamlSignIn().catch(fail);
  };

  return { loading, restartRefused, start, error };
}

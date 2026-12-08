import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { useAuthStore } from "@/stores/authStore";
import { clearPendingSsoLink } from "@/utils/navigation";
import { redeemProviderSignIn, redeemSamlSignIn } from "@/client";
import { getPendingProviderSignInOptions } from "@/client/@tanstack/react-query.gen";
import { SSO_RESTART_KEY } from "@/hooks/useSamlSignIn";

let ssoRedemption: Promise<string> | null = null;

function collectSsoSignIn(viaProvider: boolean) {
  const redeem = viaProvider ? redeemProviderSignIn : redeemSamlSignIn;
  ssoRedemption ??= redeem({ throwOnError: true })
    .then(({ data }) => data.token)
    .finally(() => {
      ssoRedemption = null;
    });
  return ssoRedemption;
}

/**
 * The sign-in page's sign-in from a session the server handed it: a `?token=` in the URL, or a
 * finished single sign-on (complete) the server kept for this browser, collected once even when the
 * page mounts twice. One through an identity provider (viaProvider) first loads who it signs in as
 * into pending and waits for confirm, so the person can turn it down. On success it signs the
 * store in, marking a provider session as one, and goes to the dashboard; on failure it leaves the
 * reason in error.
 */
export function useSsoCollection({
  queryToken,
  complete,
  viaProvider,
}: {
  queryToken: string | null;
  complete: boolean;
  viaProvider: boolean;
}) {
  const navigate = useNavigate();
  const confirmsProvider = complete && viaProvider;
  const [collecting, setCollecting] = useState(
    !!queryToken || (complete && !viaProvider),
  );
  const [confirmed, setConfirmed] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const pendingSignIn = useQuery({
    ...getPendingProviderSignInOptions(),
    enabled: confirmsProvider && !confirmed,
    refetchOnWindowFocus: false,
    retry: false,
  });

  useEffect(() => {
    if (!queryToken && !complete) return;
    if (confirmsProvider && !confirmed) return;

    const signInWith = (sessionToken: string) => {
      const { logout, loginWithToken, loginThroughProvider } =
        useAuthStore.getState();
      logout();
      return confirmsProvider
        ? loginThroughProvider(sessionToken)
        : loginWithToken(sessionToken);
    };

    if (complete) clearPendingSsoLink();
    const signedIn = complete
      ? collectSsoSignIn(viaProvider).then(signInWith)
      : signInWith(queryToken ?? "");

    signedIn
      .then(() => {
        sessionStorage.removeItem(SSO_RESTART_KEY);
        void navigate("/dashboard", { replace: true });
      })
      .catch(() => {
        setCollecting(false);
        setError(
          complete
            ? "Failed to complete the SSO sign-in. Please try again."
            : "Failed to authenticate with the provided token.",
        );
      });
  }, [
    queryToken,
    complete,
    viaProvider,
    confirmsProvider,
    confirmed,
    navigate,
  ]);

  const confirm = () => {
    setConfirmed(true);
    setCollecting(true);
  };

  return {
    loading: collecting || pendingSignIn.isLoading,
    pending: confirmed ? null : (pendingSignIn.data ?? null),
    confirm,
    error:
      error ??
      (pendingSignIn.isError
        ? "Failed to complete the SSO sign-in. Please try again."
        : null),
  };
}

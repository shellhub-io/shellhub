import { useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  getPendingProviderSignInOptions,
  redeemProviderSignIn,
  redeemSamlSignIn,
} from "@/client";
import { SSO_RESTART_KEY } from "@/hooks/useSamlSignIn";
import { useAuthStore } from "@/stores/authStore";
import {
  clearPendingSsoLink,
  consumeSignInReturn,
  mfaLoginPath,
  resolvePostLoginRedirect,
  type SsoVia,
} from "@/utils/navigation";
import { reportSignUp } from "@/utils/tagManager";

type Collected = { token: string; signedUp: boolean } | { mfaToken: string };

let ssoRedemption: Promise<Collected> | null = null;

function collectSsoSignIn(via: SsoVia): Promise<Collected> {
  // eslint-disable-next-line typescript/no-deprecated -- SAML stays supported for the configurations that already use it
  const redeem = via === "provider" ? redeemProviderSignIn : redeemSamlSignIn;
  ssoRedemption ??= redeem()
    .then(({ data, response }): Collected => {
      const mfaToken = response?.headers.get("x-mfa-token");
      if (mfaToken) return { mfaToken };
      if (!data) throw new Error("The single sign-on was not collected");
      return {
        token: data.token,
        signedUp: "signed_up" in data && data.signed_up === true,
      };
    })
    .finally(() => {
      ssoRedemption = null;
    });
  return ssoRedemption;
}

/**
 * The sign-in page's sign-in from a session the server handed it: a `?token=` in the URL, or a
 * finished single sign-on (complete) the server kept for this browser, collected once even when the
 * page mounts twice. One through an identity provider (via `provider`) first loads who it signs in as
 * into pending and waits for confirm, so the person can turn it down. On success it signs the
 * store in, marking a provider session as one, and lands as landingAfterSignIn decides: a pending
 * SSO link first, then, for a finished single sign-on, the page the sign-in page kept before the
 * round trip, then a pending device code, then the dashboard. A local account with MFA on owes its code
 * after the provider: the store keeps the MFA token, marked as a provider sign-in, and the page
 * goes to the code step, carrying the kept page as its redirect. When the server says a provider
 * sign-in created the account (`signed_up`), it reports sign_up with the provider's name. On
 * failure it leaves the reason in error.
 */
export function useSsoCollection({
  queryToken,
  complete,
  via,
}: {
  queryToken: string | null;
  complete: boolean;
  via: SsoVia;
}) {
  const navigate = useNavigate();
  const confirmsProvider = complete && via === "provider";
  const [collecting, setCollecting] = useState(
    !!queryToken || (complete && via !== "provider"),
  );
  const [confirmed, setConfirmed] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const pendingSignIn = useQuery({
    ...getPendingProviderSignInOptions(),
    enabled: confirmsProvider && !confirmed,
    refetchOnWindowFocus: false,
    retry: false,
  });
  const pendingEmail = pendingSignIn.data?.email ?? null;
  const pendingProvider = pendingSignIn.data?.provider || "provider";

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
    const collected: Promise<Collected> = complete
      ? collectSsoSignIn(via)
      : Promise.resolve({ token: queryToken ?? "", signedUp: false });

    collected
      .then(async (session) => {
        if ("mfaToken" in session) {
          useAuthStore
            .getState()
            .awaitMfaThroughProvider(session.mfaToken, pendingEmail);
          const returnTo = complete ? consumeSignInReturn(via) : null;
          void navigate(mfaLoginPath(returnTo), { replace: true });
          return;
        }

        if (session.signedUp) reportSignUp(pendingProvider);
        await signInWith(session.token);
        sessionStorage.removeItem(SSO_RESTART_KEY);
        const returnTo = complete ? consumeSignInReturn(via) : null;
        void navigate(
          resolvePostLoginRedirect(
            new URLSearchParams({ redirect: returnTo ?? "" }),
          ),
          { replace: true },
        );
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
    via,
    confirmsProvider,
    confirmed,
    pendingEmail,
    pendingProvider,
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

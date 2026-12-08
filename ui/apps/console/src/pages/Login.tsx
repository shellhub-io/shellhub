import { useState, useEffect, useEffectEvent } from "react";
import {
  useNavigate,
  Navigate,
  useLocation,
  useSearchParams,
} from "react-router-dom";
import { ArrowRightEndOnRectangleIcon } from "@heroicons/react/24/outline";
import { Button, Callout, Spinner } from "@shellhub/design-system/primitives";
import { useAuthStore } from "../stores/authStore";
import { features } from "@/edition";
import {
  clearPendingSsoLink,
  getSafeRedirect,
  setPendingSsoLink,
} from "@/utils/navigation";
import AuthConnectorButtons from "@/components/auth/AuthConnectorButtons";
import { useAuthConnectors } from "@/hooks/useAuthRequests";
import PendingDeviceCallout from "@/components/auth/PendingDeviceCallout";
import AuthActions from "@/components/auth/AuthActions";
import SignInForm from "@/components/auth/SignInForm";
import ScreenIntro from "@/components/layout/ScreenIntro";
import { isTokenExpired } from "@/utils/authToken";
import ProviderSignInConfirm from "@/components/auth/ProviderSignInConfirm";
import {
  getInfo,
  getPendingProviderSignIn,
  getSamlAuthUrl,
  redeemProviderSignIn,
  redeemSamlSignIn,
  switchProviderAccount,
  type GetPendingProviderSignInResponse,
  type Info,
} from "@/client";

const SSO_RESTART_KEY = "shellhub.ssoRestart";
const SSO_RESTART_WINDOW_MS = 2 * 60_000;

function restartedRecently() {
  const restartedAt = Number(sessionStorage.getItem(SSO_RESTART_KEY));
  return restartedAt > 0 && Date.now() - restartedAt < SSO_RESTART_WINDOW_MS;
}

function leaveForAnotherAccount() {
  clearPendingSsoLink();
  void switchProviderAccount({ throwOnError: true })
    .then(({ data }) => window.location.assign(data.url))
    .catch(() => window.location.assign("/login?sso=switched&upstream=kept"));
}

function providerSignInFailure(code: string) {
  switch (code) {
    case "invalid_state":
      return "That sign-in did not start in this browser, or it expired. Please try again.";
    case "unverified_email":
      return "Your identity provider did not confirm your email address, so ShellHub cannot sign you in with it.";
    case "unknown_provider":
      return "That identity provider is no longer set up. Choose another way to sign in.";
    case "unavailable":
      return "Sign-in through identity providers is not available right now. Please try again later.";
    case "email_bound":
      return "An account with this email already signs in another way. Use that sign-in, or ask your administrator.";
    default:
      return "Sign-in through your identity provider failed. Please try again or contact your administrator.";
  }
}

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

async function startSsoSignIn() {
  clearPendingSsoLink();
  const { data } = await getSamlAuthUrl({ throwOnError: true });
  window.location.replace(data.url);
}

/**
 * The sign-in page. What it offers depends on the edition (SAML exists only on enterprise, the
 * identity providers the server brokers on enterprise and cloud, sign-up only on cloud) and on
 * where the user was going, which it returns them to afterwards. Reached with `signOut: true` in
 * the location state, it ends the current session itself and keeps the notice beside it. Reached
 * with `?sso=start`, where the server sends a sign-in the IdP started on its own, it starts an
 * SSO sign-in, and shows an error instead if it started one in this tab within the last two
 * minutes, which means the IdP keeps sending sign-ins it was not asked for. A session whose
 * token expired counts as signed out here, so it neither sends the page away nor blocks the
 * sign-in. Reached with `?sso=complete`, where the server sends a finished SSO sign-in, it
 * collects the session the server kept for this browser, once; one through an identity provider
 * first shows who it signs in as and waits for the person to continue or use another account.
 * Reached with `?sso=link`, where the server sends an SSO sign-in whose email matched an
 * existing account, it ends any session in the tab, asks for that account's own sign-in, which
 * then confirms the link, and drops the parameter from the URL, so going back to the page later
 * does not ask again. Both carry `&via=provider` when the sign-in went through an identity
 * provider rather than SAML, and `?sso_error` reports a sign-in through one that failed. A link
 * a provider left offers whoever is not the account's owner to use another account, which signs
 * the browser out of the provider; `?sso=switched` is where that lands, with `&upstream=kept`
 * when the provider has no sign-out ShellHub can send the browser to. `?sso=signed_out` is where
 * a sign-out that also signed the browser out of its provider lands.
 */
export default function Login() {
  const { selfService, instanceLicense, identityProviders } = features();
  const location = useLocation();
  const { notice, signOut } = (location.state ?? {}) as {
    notice?: string;
    signOut?: boolean;
  };

  const [searchParams] = useSearchParams();
  const queryToken = searchParams.get("token");
  const ssoComplete = searchParams.get("sso") === "complete";
  const [ssoLink] = useState(() => searchParams.get("sso") === "link");
  const [viaProvider] = useState(() => searchParams.get("via") === "provider");
  const missingAssertions = searchParams.get("missing_assertions");
  const ssoError = searchParams.get("sso_error");
  const ssoSwitched = searchParams.get("sso") === "switched";
  const ssoSignedOut = searchParams.get("sso") === "signed_out";
  const upstreamKept = searchParams.get("upstream") === "kept";
  const { connectors } = useAuthConnectors(identityProviders);
  const token = useAuthStore((s) => s.token);
  const signedIn = token !== null && !isTokenExpired(token);
  const ssoRestart = searchParams.get("sso") === "start" && !signedIn;
  const [ssoRestartRefused] = useState(() => ssoRestart && restartedRecently());
  const [tokenLoading, setTokenLoading] = useState(!!queryToken || ssoComplete);
  const confirmsProvider = ssoComplete && viaProvider;
  const [pendingSignIn, setPendingSignIn] =
    useState<GetPendingProviderSignInResponse | null>(null);
  const [confirmed, setConfirmed] = useState(false);
  const [authentication, setAuthentication] = useState<
    Info["authentication"] | null
  >(null);
  const [ssoLoading, setSsoLoading] = useState(
    ssoRestart && !ssoRestartRefused,
  );
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const { token: stored, logout } = useAuthStore.getState();
    if (stored && isTokenExpired(stored)) {
      logout();
    }
  }, []);

  useEffect(() => {
    if (notice) {
      window.history.replaceState({}, document.title);
    }
  }, [notice]);

  useEffect(() => {
    if (signOut) {
      useAuthStore.getState().logout();
    }
  }, [signOut]);

  const navigate = useNavigate();

  useEffect(() => {
    if (ssoLink) {
      useAuthStore.getState().logout();
      setPendingSsoLink(viaProvider ? "provider" : "saml");
      void navigate({ search: "" }, { replace: true });
    }
  }, [ssoLink, viaProvider, navigate]);

  useEffect(() => {
    void getInfo()
      .then(({ data }) => setAuthentication(data?.authentication ?? null))
      .catch(() => setAuthentication(null));
  }, []);

  useEffect(() => {
    if (!queryToken && !ssoComplete) return;
    if (confirmsProvider && !confirmed) return;

    const signInWith = (sessionToken: string) => {
      const { logout, loginWithToken } = useAuthStore.getState();
      logout();
      return loginWithToken(sessionToken);
    };

    if (ssoComplete) clearPendingSsoLink();
    const signedIn = ssoComplete
      ? collectSsoSignIn(viaProvider).then(signInWith)
      : signInWith(queryToken ?? "");

    signedIn
      .then(() => {
        if (ssoComplete && viaProvider) {
          useAuthStore.setState({ providerSignIn: true });
        }
        sessionStorage.removeItem(SSO_RESTART_KEY);
        void navigate("/dashboard", { replace: true });
      })
      .catch(() => {
        setTokenLoading(false);
        setError(
          ssoComplete
            ? "Failed to complete the SSO sign-in. Please try again."
            : "Failed to authenticate with the provided token.",
        );
      });
  }, [
    queryToken,
    ssoComplete,
    viaProvider,
    confirmsProvider,
    confirmed,
    navigate,
  ]);

  useEffect(() => {
    if (!confirmsProvider) return;

    getPendingProviderSignIn({ throwOnError: true })
      .then(({ data }) => setPendingSignIn(data))
      .catch(() =>
        setError("Failed to complete the SSO sign-in. Please try again."),
      )
      .finally(() => setTokenLoading(false));
  }, [confirmsProvider]);

  const failSsoStart = () => {
    sessionStorage.removeItem(SSO_RESTART_KEY);
    setError("Failed to retrieve SSO login URL. Please try again.");
    setSsoLoading(false);
  };
  const onRestartFailed = useEffectEvent(failSsoStart);

  useEffect(() => {
    if (!ssoRestart) return;

    if (ssoRestartRefused) {
      sessionStorage.removeItem(SSO_RESTART_KEY);
      return;
    }

    sessionStorage.setItem(SSO_RESTART_KEY, String(Date.now()));
    startSsoSignIn().catch(() => onRestartFailed());
  }, [ssoRestart, ssoRestartRefused]);

  const handleSsoLogin = () => {
    setSsoLoading(true);
    startSsoSignIn().catch(failSsoStart);
  };

  const showLocalForm = !instanceLicense || authentication?.local === true;
  const ssoOnly = instanceLicense && authentication?.local === false;
  const samlEnabled = instanceLicense && !!authentication?.saml;
  const signInOptions = connectors.length + (samlEnabled ? 1 : 0);
  const soleOption = ssoOnly && signInOptions === 1;

  if (signedIn && !queryToken && !ssoComplete && !ssoLink && !signOut) {
    return <Navigate to="/" replace />;
  }

  if (pendingSignIn && !confirmed) {
    return (
      <ProviderSignInConfirm
        {...pendingSignIn}
        onContinue={() => {
          setConfirmed(true);
          setTokenLoading(true);
        }}
        onSwitch={leaveForAnotherAccount}
      />
    );
  }

  if (tokenLoading) {
    return (
      <div className="flex items-center justify-center min-h-[60vh]">
        <Spinner size="xl" />
      </div>
    );
  }

  return (
    <>
      <ScreenIntro
        eyebrow="Sign in"
        title="Sign in to ShellHub"
        lead="Access your devices, sessions, and security rules from a single dashboard."
      />

      <div className="flex flex-col gap-3 mb-6 empty:hidden">
        <PendingDeviceCallout />
        {notice && <Callout variant="success">{notice}</Callout>}
        {missingAssertions && (
          <Callout variant="error">
            The SSO configuration is incomplete due to missing required
            mappings. Please contact your administrator.
          </Callout>
        )}
        {ssoRestartRefused && (
          <Callout variant="error">
            Your identity provider keeps starting sign-ins ShellHub did not
            request. Use the SSO button to sign in.
          </Callout>
        )}
        {ssoLink && authentication?.local === false && (
          <Callout variant="error">
            An account with your email already exists, and it can be linked to
            single sign-on only by signing in to it with its password, which
            this instance does not allow. Ask an administrator to turn on local
            sign-in while you link it.
          </Callout>
        )}
        {ssoLink && authentication?.local !== false && (
          <Callout variant="info">
            An account with your email already exists. Sign in to it with its
            password to link it to single sign-on.
            {viaProvider && (
              <>
                {" "}
                <button
                  type="button"
                  className="underline underline-offset-2"
                  onClick={leaveForAnotherAccount}
                >
                  Not you? Use another account
                </button>
              </>
            )}
          </Callout>
        )}
        {ssoSignedOut && (
          <Callout variant="info">
            You signed out of ShellHub and of your identity provider.
          </Callout>
        )}
        {ssoSwitched && (
          <Callout variant="info">
            {upstreamKept
              ? "Sign out of your account at the identity provider in this browser, then sign in again with another one."
              : "You signed out of your identity provider. Sign in again with another account."}
          </Callout>
        )}
        {ssoError && (
          <Callout variant="error">{providerSignInFailure(ssoError)}</Callout>
        )}
        {error && <Callout variant="error">{error}</Callout>}
      </div>

      {signInOptions > 0 && (
        <div className="flex flex-col gap-3">
          <AuthConnectorButtons
            connectors={connectors}
            variant={soleOption ? "primary" : "secondary"}
          />

          {samlEnabled && (
            <Button
              variant={soleOption ? "primary" : "secondary"}
              fullWidth
              loading={ssoLoading}
              disabled={ssoLoading}
              icon={<ArrowRightEndOnRectangleIcon className="w-4 h-4" />}
              data-testid="sso-btn"
              onClick={handleSsoLogin}
            >
              {`Continue with ${authentication?.saml_name ?? "SAML"}`}
            </Button>
          )}

          {!ssoOnly && (
            <div className="flex items-center gap-3 my-2">
              <div className="flex-1 h-px bg-border" />
              <span className="text-2xs font-mono text-text-muted uppercase tracking-label">
                or
              </span>
              <div className="flex-1 h-px bg-border" />
            </div>
          )}
        </div>
      )}

      {showLocalForm && (
        <SignInForm
          redirect={getSafeRedirect(new URLSearchParams(location.search))}
        />
      )}

      {selfService && (
        <div className="mt-4">
          <AuthActions
            links={[
              { label: "Forgot password?", to: "/forgot-password" },
              { label: "Don't have an account? Sign up", to: "/sign-up" },
            ]}
          />
        </div>
      )}
    </>
  );
}

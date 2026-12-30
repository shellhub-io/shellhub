import { ArrowRightEndOnRectangleIcon } from "@heroicons/react/24/outline";
import { Button, Spinner } from "@shellhub/design-system/primitives";
import { useState, useEffect } from "react";
import {
  useNavigate,
  Navigate,
  useLocation,
  useSearchParams,
} from "react-router-dom";
import { getInfo, type Info } from "@/client";
import AuthActions from "@/components/auth/AuthActions";
import AuthConnectorButtons from "@/components/auth/AuthConnectorButtons";
import LoginNotices from "@/components/auth/LoginNotices";
import OrDivider from "@/components/auth/OrDivider";
import ProviderSignInConfirm from "@/components/auth/ProviderSignInConfirm";
import SignInForm from "@/components/auth/SignInForm";
import ScreenIntro from "@/components/layout/ScreenIntro";
import { features } from "@/edition";
import { useAuthConnectors } from "@/hooks/useAuthRequests";
import { useSamlSignIn } from "@/hooks/useSamlSignIn";
import { useSsoCollection } from "@/hooks/useSsoCollection";
import { useFriendly } from "@/stores/interfaceStore";
import { hasUsableToken, isTokenExpired } from "@/utils/authToken";
import {
  getSafeRedirect,
  setPendingSsoLink,
  consumeSignInReturn,
} from "@/utils/navigation";
import { leaveForAnotherAccount } from "@/utils/providerAccountSwitch";
import { readSsoLanding } from "@/utils/ssoLanding";
import { useAuthStore } from "../stores/authStore";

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
 * a sign-out that also signed the browser out of its provider lands. It, `?sso=switched` and a
 * provider sign-in that failed take back the page kept before the round trip, so the next
 * sign-in returns there.
 */
export default function Login() {
  const friendly = useFriendly();
  const { selfService, instanceLicense, identityProviders } = features();
  const location = useLocation();
  const navigate = useNavigate();
  const { notice, signOut } = (location.state ?? {}) as {
    notice?: string;
    signOut?: boolean;
  };

  const [searchParams] = useSearchParams();
  const queryToken = searchParams.get("token");
  const landing = readSsoLanding(searchParams);
  const [linking] = useState(() => landing.step === "link");
  const [via] = useState(() => landing.via);
  const complete = landing.step === "complete";

  const { connectors } = useAuthConnectors(identityProviders);
  const token = useAuthStore((s) => s.token);
  const signedIn = hasUsableToken(token);
  const [authentication, setAuthentication] = useState<
    Info["authentication"] | null
  >(null);

  const collection = useSsoCollection({ queryToken, complete, via });
  const saml = useSamlSignIn(landing.step === "start" && !signedIn);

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

  const providerFailed =
    landing.error !== null || (via === "provider" && collection.error !== null);

  useEffect(() => {
    if (
      landing.step !== "signed_out" &&
      landing.step !== "switched" &&
      !providerFailed
    ) {
      return;
    }
    const back = consumeSignInReturn("provider");
    if (back) {
      const search = new URLSearchParams([...searchParams, ["redirect", back]]);
      void navigate({ search: `?${search.toString()}` }, { replace: true });
    }
  }, [landing.step, providerFailed, searchParams, navigate]);

  useEffect(() => {
    if (linking) {
      useAuthStore.getState().logout();
      setPendingSsoLink(via);
      const back = consumeSignInReturn(via);
      void navigate(
        { search: back ? `?redirect=${encodeURIComponent(back)}` : "" },
        { replace: true },
      );
    }
  }, [linking, via, navigate]);

  useEffect(() => {
    void getInfo({ throwOnError: true })
      .then(({ data }) => setAuthentication(data?.authentication ?? null))
      .catch(() => setAuthentication(null));
  }, []);

  const showLocalForm = !instanceLicense || authentication?.local === true;
  const ssoOnly = instanceLicense && authentication?.local === false;
  const samlEnabled = instanceLicense && !!authentication?.saml;
  const signInOptions = connectors.length + (samlEnabled ? 1 : 0);
  const soleOption = ssoOnly && signInOptions === 1;

  if (signedIn && !queryToken && !complete && !linking && !signOut) {
    return <Navigate to="/" replace />;
  }

  if (collection.pending) {
    return (
      <ProviderSignInConfirm
        {...collection.pending}
        onContinue={collection.confirm}
        onSwitch={leaveForAnotherAccount}
      />
    );
  }

  if (collection.loading) {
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
        title={friendly ? "Welcome back" : "Sign in to ShellHub"}
        lead={
          friendly
            ? "Sign in to your account"
            : "Access your devices, sessions, and security rules from a single dashboard."
        }
      />

      <LoginNotices
        notice={notice}
        landing={{ ...landing, via }}
        linking={linking}
        localAllowed={authentication?.local !== false}
        restartRefused={saml.restartRefused}
        errors={[collection.error, saml.error]}
      />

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
              loading={saml.loading}
              icon={<ArrowRightEndOnRectangleIcon className="w-4 h-4" />}
              onClick={() =>
                saml.start(
                  getSafeRedirect(new URLSearchParams(location.search), ""),
                )
              }
            >
              {`Continue with ${authentication?.saml_name ?? "SAML"}`}
            </Button>
          )}

          {!ssoOnly && <OrDivider />}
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

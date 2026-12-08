import type { SsoLinkVia } from "@/utils/navigation";

/**
 * Where the server sent the browser on the sign-in page, read from its query: `sso=start` for a
 * sign-in the IdP started on its own, `complete` for a finished one to collect, `link` for one
 * whose email matched an existing account, `switched` after leaving for another account and
 * `signed_out` after signing out of the provider too.
 */
export type SsoStep = "start" | "complete" | "link" | "switched" | "signed_out";

/**
 * The single sign-on part of the sign-in page's query. step is null when `sso` names none of the
 * steps, and via says which sign-in the step belongs to.
 */
export interface SsoLanding {
  step: SsoStep | null;
  via: SsoLinkVia;
  upstreamKept: boolean;
  error: string | null;
  missingAssertions: string | null;
}

const STEPS: readonly SsoStep[] = [
  "start",
  "complete",
  "link",
  "switched",
  "signed_out",
];

/**
 * Which sign-in a query's `via` names: `provider` for one through an identity provider the server
 * brokers, SAML for anything else.
 */
export function readSsoVia(search: URLSearchParams): SsoLinkVia {
  return search.get("via") === "provider" ? "provider" : "saml";
}

/**
 * Reads the single sign-on part of the sign-in page's query. `via=provider` marks a sign-in through
 * an identity provider rather than SAML, `upstream=kept` a switch whose provider had no sign-out to
 * send the browser to, and `sso_error` and `missing_assertions` a sign-in that failed.
 */
export function readSsoLanding(search: URLSearchParams): SsoLanding {
  const sso = search.get("sso");

  return {
    step: STEPS.find((step) => step === sso) ?? null,
    via: readSsoVia(search),
    upstreamKept: search.get("upstream") === "kept",
    error: search.get("sso_error"),
    missingAssertions: search.get("missing_assertions"),
  };
}

/**
 * The text for a sign-in through an identity provider that failed with code, the callback's
 * `sso_error`.
 */
export function providerSignInFailure(code: string): string {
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

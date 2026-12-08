import { isSdkError } from "@/api/errors";

/**
 * What the page says when a change fails: the API answers 400 when the change would leave no way
 * to sign in (local, SAML or an identity provider), 409 while another such change runs, and
 * anything else is failure, described by fallback.
 */
export function signInChangeError(err: unknown, fallback: string): string {
  if (isSdkError(err) && err.status === 400) {
    return "You cannot turn off every way to sign in.";
  }
  if (isSdkError(err) && err.status === 409) {
    return "Another change to sign-in is in progress. Try again in a moment.";
  }
  return fallback;
}

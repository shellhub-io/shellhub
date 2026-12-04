import { isSdkError } from "@/api/errors";

/**
 * What the page says when a change fails: the API answers 400 when the change would leave no way
 * to sign in (local, SAML or an identity provider), and anything else is failure, described by
 * fallback.
 */
export function signInChangeError(err: unknown, fallback: string): string {
  return isSdkError(err) && err.status === 400
    ? "You cannot turn off every way to sign in."
    : fallback;
}

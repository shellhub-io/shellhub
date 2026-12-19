import { useAuthStore } from "@/stores/authStore";
import { mockUserAuth } from "./factories";

/** JWT that passes `isTokenExpired` — use in tests that need an authenticated customInstance. */
export const VALID_JWT =
  "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJleHAiOjk5OTk5OTk5OTksInN1YiI6InRlc3QifQ.fake-sig";

/** A JWT whose `exp` claim is `exp`, in seconds, and whose other claims are `claims`. */
export function jwtExpiringAt(
  exp: number,
  claims: Record<string, unknown> = {},
) {
  return `eyJhbGciOiJIUzI1NiJ9.${btoa(JSON.stringify({ ...claims, exp }))}.sig`;
}

/** JWT that `isTokenExpired` reports expired: a session left in storage after it ran out. */
export const EXPIRED_JWT = jwtExpiringAt(1);

type AuthData = Pick<
  ReturnType<typeof useAuthStore.getState>,
  | "name"
  | "user"
  | "username"
  | "email"
  | "recoveryEmail"
  | "mfaEnabled"
  | "origin"
  | "token"
  | "userId"
  | "tenant"
  | "role"
  | "isAdmin"
  | "onboardingSurvey"
  | "impersonated"
  | "providerSignIn"
>;

/**
 * Puts a signed-in user in the auth store, so a test can start from an authenticated state
 * without going through sign-in.
 */
export function seedAuthStore(overrides: Partial<AuthData> = {}) {
  const auth = mockUserAuth();
  useAuthStore.setState({
    name: auth.name,
    user: auth.user,
    username: auth.user,
    email: auth.email,
    recoveryEmail: auth.recovery_email,
    mfaEnabled: auth.mfa,
    origin: auth.origin,
    token: auth.token,
    userId: auth.id,
    tenant: auth.tenant,
    role: auth.role,
    isAdmin: auth.admin,
    onboardingSurvey: auth.onboarding_survey,
    impersonated: auth.impersonated,
    providerSignIn: false,
    ...overrides,
  });
}

import { expect } from "@playwright/test";
import { apiKeyCreate, generateInvitationLink, login } from "@/client";
import { createClient } from "@/client/client";
import { requireEnv } from "./env";
import { buildShortId } from "./seed";

type Credential = { token: string } | { apiKey: string };

const client = createClient({ baseUrl: requireEnv("E2E_BASE_URL") });

client.interceptors.error.use((error, response, request) =>
  response && request && !response.ok
    ? new Error(
        `${request.method} ${request.url}: ${response.status} ${typeof error === "string" ? error : JSON.stringify(error)}`,
      )
    : error,
);

function authHeaders(auth?: Credential): Record<string, string> {
  if (!auth) return {};
  if ("token" in auth) return { Authorization: `Bearer ${auth.token}` };
  return { "X-API-Key": auth.apiKey };
}

/**
 * The options every SDK call from a spec spreads first: the client that targets the stack, the
 * headers that send auth (a session token as a Bearer header, an API key as X-API-Key, or none),
 * and throwOnError, so a non-2xx answer rejects with an error that names the method, the URL and
 * the status.
 */
export function buildRequestContext(auth?: Credential) {
  return { client, headers: authHeaders(auth), throwOnError: true as const };
}

type StatusContext = Omit<
  ReturnType<typeof buildRequestContext>,
  "throwOnError"
> & { throwOnError: false };

/**
 * An SDK call that expectStatus can send with throwOnError off, so a refusal comes back as a
 * response and not as a rejection.
 */
export type Endpoint = (
  opts: StatusContext,
) => Promise<{ response?: Response }>;

/**
 * Sends endpoint with auth and fails the test unless the response status is expected. The failure
 * names the credential kind and the URL. Use it to assert a refusal, which buildRequestContext
 * would turn into a rejection.
 */
export async function expectStatus(
  endpoint: Endpoint,
  auth: Credential,
  expected: number,
) {
  const { response } = await endpoint({
    ...buildRequestContext(auth),
    throwOnError: false,
  });
  const via = "token" in auth ? "token" : "API key";
  expect(response?.status, `${via} on ${response?.url}`).toBe(expected);
}

/**
 * Tries to sign in as username with attemptedPassword and fails the test unless the login status is
 * status. For lockout and wrong-password cases, where the login is meant to fail.
 */
export async function expectLoginStatus(
  username: string,
  attemptedPassword: string,
  status: number,
) {
  const { response } = await login({
    ...buildRequestContext(),
    throwOnError: false,
    body: { username, password: attemptedPassword },
  });
  expect(response?.status, `signing in as ${username}`).toBe(status);
}

/**
 * Signs in as username through the API and returns the session the server issued, with its token,
 * tenant and user id. Rejects when the login is refused.
 */
export async function loginAs(username: string, password: string) {
  const { data } = await login({
    ...buildRequestContext(),
    body: { username, password },
  });
  return data;
}

/**
 * Invites email into tenant as an observer, acting with the session token, and returns the address
 * with the invitation link. Rejects when the server refuses the invitation or answers without a
 * link.
 */
export async function invite(token: string, tenant: string, email: string) {
  const { data } = await generateInvitationLink({
    ...buildRequestContext({ token }),
    path: { tenant },
    body: { email, role: "observer" },
  });
  if (!data.link) throw new Error(`expected an invitation link for ${email}`);
  return { email, link: data.link };
}

/**
 * Creates a namespace API key that never expires, acting with the session token, and returns its
 * random name with the key. Rejects when the server refuses.
 */
export async function createApiKey(token: string) {
  const name = `e2e-key-${buildShortId()}`;
  const { data } = await apiKeyCreate({
    ...buildRequestContext({ token }),
    body: { name, expires_at: -1 },
  });
  return { name, key: data.key };
}

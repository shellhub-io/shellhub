/**
 * What the shellhub command line client asks for when it opens the browser: the loopback port its
 * callback listens on, the state it will check on return, and the PKCE challenge the code gets
 * bound to.
 */
export interface CliLoginRequest {
  port: number;
  state: string;
  challenge: string;
}

const BASE64URL = /^[A-Za-z0-9_-]+$/;

/**
 * Reads the client's request from the query string, or null when any part is missing or
 * malformed. The port must be an unprivileged one, the state 16 to 128 base64url characters and
 * the challenge the 43 characters of a base64url SHA-256.
 */
export function readCliLoginRequest(
  params: URLSearchParams,
): CliLoginRequest | null {
  const port = Number(params.get("port"));
  const state = params.get("state") ?? "";
  const challenge = params.get("challenge") ?? "";

  if (!Number.isInteger(port) || port < 1024 || port > 65535) return null;
  if (state.length < 16 || state.length > 128 || !BASE64URL.test(state))
    return null;
  if (challenge.length !== 43 || !BASE64URL.test(challenge)) return null;

  return { port, state, challenge };
}

/**
 * The client's loopback callback carrying code back. It always names 127.0.0.1, never a host
 * from the query string, so the page cannot be made to send a code anywhere else.
 */
export function cliCallbackURL(request: CliLoginRequest, code: string): string {
  const url = new URL(`http://127.0.0.1:${request.port}/callback`);
  url.searchParams.set("code", code);
  url.searchParams.set("state", request.state);
  return url.toString();
}

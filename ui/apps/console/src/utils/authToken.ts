function tokenPayload(token: string): unknown {
  const base64 = token.split(".")[1].replaceAll("-", "+").replaceAll("_", "/");
  return JSON.parse(atob(base64.padEnd(Math.ceil(base64.length / 4) * 4, "=")));
}

/**
 * Whether a session token can no longer be used: its `exp` claim is in the past, or it is not a
 * JWT whose payload can be read, which the server would refuse anyway.
 */
export function isTokenExpired(token: string): boolean {
  try {
    const payload = tokenPayload(token);
    if (typeof payload === "object" && payload !== null && "exp" in payload) {
      const { exp } = payload;
      return typeof exp === "number" && exp * 1000 < Date.now();
    }
    return false;
  } catch {
    return true;
  }
}

/**
 * The session a token was signed in with: its `sid` claim, or null for a token that names none,
 * issued before sessions were recorded, or that is not a JWT whose payload can be read.
 */
export function tokenSessionId(token: string): string | null {
  try {
    const payload = tokenPayload(token);
    if (typeof payload === "object" && payload !== null && "sid" in payload) {
      const { sid } = payload;
      return typeof sid === "string" && sid !== "" ? sid : null;
    }
    return null;
  } catch {
    return null;
  }
}

/**
 * Whether token is a session token that can still be used: present and not expired.
 */
export function hasUsableToken(token: string | null): token is string {
  return token !== null && !isTokenExpired(token);
}

/**
 * Whether the login page was opened to finish or start a sign-in the server sent it, so a stale
 * session in the store must not send the page away: `?token=` from "Login as User",
 * `?sso=complete` from a finished SSO sign-in, `?sso=start` from a sign-in the IdP started, or
 * `?sso=link` from an SSO sign-in that matched an existing account.
 */
export function isSignInLanding(search: string): boolean {
  const params = new URLSearchParams(search);
  const sso = params.get("sso");
  return (
    params.has("token") ||
    sso === "complete" ||
    sso === "start" ||
    sso === "link"
  );
}

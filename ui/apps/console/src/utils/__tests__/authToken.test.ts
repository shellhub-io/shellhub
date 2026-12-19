import { describe, expect, it } from "vitest";
import { EXPIRED_JWT, jwtExpiringAt, VALID_JWT } from "@/tests/seedAuthStore";
import {
  isSignInLanding,
  isTokenExpired,
  tokenSessionId,
} from "@/utils/authToken";

function base64urlJwt(claims: Record<string, unknown>) {
  const payload = btoa(JSON.stringify(claims))
    .replaceAll("+", "-")
    .replaceAll("/", "_")
    .replace(/=+$/, "");
  return `eyJhbGciOiJIUzI1NiJ9.${payload}.sig`;
}

const URL_SAFE_JWT = base64urlJwt({
  sid: "session-1",
  username: "???",
  exp: 9999999999,
});

describe("isTokenExpired", () => {
  it.each([
    ["a token whose exp is in the future", VALID_JWT, false],
    ["a token whose exp has passed", EXPIRED_JWT, true],
    ["a value that is not a JWT", "not-a-jwt", true],
    ["a token whose payload uses the URL-safe alphabet", URL_SAFE_JWT, false],
  ])("reports %s", (_, token, expired) => {
    expect(isTokenExpired(token)).toBe(expired);
  });
});

describe("tokenSessionId", () => {
  it.each([
    [
      "the session a token names",
      jwtExpiringAt(9999999999, { sid: "session-1" }),
      "session-1",
    ],
    ["the session of a URL-safe payload", URL_SAFE_JWT, "session-1"],
    ["nothing for a token that names none", VALID_JWT, null],
    ["nothing for a value that is not a JWT", "not-a-jwt", null],
  ])("reads %s", (_, token, sid) => {
    expect(tokenSessionId(token)).toBe(sid);
  });
});

describe("isSignInLanding", () => {
  it.each([
    ["?token=abc", true],
    ["?sso=complete", true],
    ["?sso_code=abc", false],
    ["?sso=start", true],
    ["?sso=link", true],
    ["?sso=other", false],
    ["?redirect=%2Fdevices", false],
    ["", false],
  ])("reports %s as %s", (search, landing) => {
    expect(isSignInLanding(search)).toBe(landing);
  });
});

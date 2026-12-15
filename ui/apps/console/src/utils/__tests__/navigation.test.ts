import { describe, it, expect, beforeEach } from "vitest";
import {
  getSafeRedirect,
  setPendingDeviceCode,
  clearPendingDeviceCode,
  consumePendingDeviceCode,
  hasPendingDeviceCode,
  resolvePostLoginRedirect,
  PENDING_DEVICE_CODE_KEY,
  PENDING_SSO_LINK_KEY,
  setPendingSsoLink,
  clearPendingSsoLink,
  landingAfterSignIn,
  signInPathFrom,
} from "../navigation";

function params(value?: string): URLSearchParams {
  const p = new URLSearchParams();
  if (value !== undefined) p.set("redirect", value);
  return p;
}

describe("getSafeRedirect", () => {
  describe("safe paths — returned as-is", () => {
    it("returns a simple absolute path", () => {
      expect(getSafeRedirect(params("/dashboard"))).toBe("/dashboard");
    });

    it("returns a nested path", () => {
      expect(getSafeRedirect(params("/settings/profile"))).toBe(
        "/settings/profile",
      );
    });

    it("returns a path with a query string", () => {
      expect(getSafeRedirect(params("/devices?page=2"))).toBe(
        "/devices?page=2",
      );
    });

    it("returns a path with a hash fragment", () => {
      expect(getSafeRedirect(params("/namespaces#list"))).toBe(
        "/namespaces#list",
      );
    });
  });

  describe("unsafe paths — fall back to default", () => {
    it("rejects protocol-relative URL starting with //", () => {
      expect(getSafeRedirect(params("//evil.com"))).toBe("/dashboard");
    });

    it("rejects backslash trick starting with /\\", () => {
      expect(getSafeRedirect(params("/\\evil.com"))).toBe("/dashboard");
    });

    it("rejects a bare domain without leading slash", () => {
      expect(getSafeRedirect(params("evil.com/path"))).toBe("/dashboard");
    });

    it("rejects an http:// URL", () => {
      expect(getSafeRedirect(params("http://evil.com"))).toBe("/dashboard");
    });

    it("rejects an https:// URL", () => {
      expect(getSafeRedirect(params("https://evil.com"))).toBe("/dashboard");
    });
  });

  describe("missing or empty param", () => {
    it("falls back to /dashboard when redirect param is absent", () => {
      expect(getSafeRedirect(new URLSearchParams())).toBe("/dashboard");
    });

    it("falls back to /dashboard when redirect param is empty string", () => {
      expect(getSafeRedirect(params(""))).toBe("/dashboard");
    });
  });

  describe("custom fallback", () => {
    it("uses the provided fallback when redirect param is absent", () => {
      expect(getSafeRedirect(new URLSearchParams(), "/home")).toBe("/home");
    });

    it("uses the provided fallback when redirect is unsafe", () => {
      expect(getSafeRedirect(params("//evil.com"), "/home")).toBe("/home");
    });

    it("ignores the custom fallback when redirect is safe", () => {
      expect(getSafeRedirect(params("/devices"), "/home")).toBe("/devices");
    });
  });
});

describe("pending device code", () => {
  beforeEach(() => {
    localStorage.removeItem(PENDING_DEVICE_CODE_KEY);
  });

  it("clearPendingDeviceCode removes the key", () => {
    setPendingDeviceCode("ABC");
    clearPendingDeviceCode();
    expect(localStorage.getItem(PENDING_DEVICE_CODE_KEY)).toBeNull();
  });

  it("consumePendingDeviceCode returns and removes the code", () => {
    setPendingDeviceCode("WXYZ2K7Q");
    expect(consumePendingDeviceCode()).toBe("WXYZ2K7Q");
    expect(localStorage.getItem(PENDING_DEVICE_CODE_KEY)).toBeNull();
  });

  it("consumePendingDeviceCode returns null when no key exists", () => {
    expect(consumePendingDeviceCode()).toBeNull();
  });

  it("a second setPendingDeviceCode overwrites the first", () => {
    setPendingDeviceCode("OLD");
    setPendingDeviceCode("NEW");
    expect(consumePendingDeviceCode()).toBe("NEW");
  });

  it("hasPendingDeviceCode returns true when a code exists", () => {
    setPendingDeviceCode("WXYZ2K7Q");
    expect(hasPendingDeviceCode()).toBe(true);
  });

  it("hasPendingDeviceCode returns false when no code exists", () => {
    expect(hasPendingDeviceCode()).toBe(false);
  });
});

describe("resolvePostLoginRedirect", () => {
  beforeEach(() => {
    localStorage.removeItem(PENDING_DEVICE_CODE_KEY);
  });

  it("returns /accept-device with the pending code when no explicit redirect", () => {
    setPendingDeviceCode("WXYZ2K7Q");
    expect(resolvePostLoginRedirect(new URLSearchParams())).toBe(
      "/accept-device?code=WXYZ2K7Q",
    );
    expect(localStorage.getItem(PENDING_DEVICE_CODE_KEY)).toBeNull();
  });

  it("returns the explicit redirect and leaves the code untouched", () => {
    setPendingDeviceCode("WXYZ2K7Q");
    expect(resolvePostLoginRedirect(params("/devices"))).toBe("/devices");
    expect(hasPendingDeviceCode()).toBe(true);
  });

  it("returns /dashboard when no redirect and no pending code", () => {
    expect(resolvePostLoginRedirect(new URLSearchParams())).toBe("/dashboard");
  });

  it("encodes special characters in the code", () => {
    setPendingDeviceCode("A&B=C");
    expect(resolvePostLoginRedirect(new URLSearchParams())).toBe(
      "/accept-device?code=A%26B%3DC",
    );
  });
});

describe("pending SSO link", () => {
  beforeEach(() => {
    localStorage.removeItem(PENDING_DEVICE_CODE_KEY);
    sessionStorage.removeItem(PENDING_SSO_LINK_KEY);
  });

  it("sends the next sign-in to confirm the link, once", () => {
    setPendingSsoLink();

    expect(landingAfterSignIn("/dashboard")).toBe("/sso-link");
    expect(landingAfterSignIn("/devices")).toBe("/devices");
  });

  it("confirms the link before acting on a pending device code, keeping the code", () => {
    setPendingSsoLink();
    setPendingDeviceCode("WXYZ2K7Q");

    expect(landingAfterSignIn("/dashboard")).toBe("/sso-link");
    expect(hasPendingDeviceCode()).toBe(true);
  });

  it("sends a link an identity provider left to confirm it through the provider", () => {
    setPendingSsoLink("provider");

    expect(landingAfterSignIn("/dashboard")).toBe("/sso-link?via=provider");
  });

  it.each([
    ["SAML", "saml" as const, "/sso-link?redirect=%2Fauthorize%2Freq-1"],
    [
      "an identity provider",
      "provider" as const,
      "/sso-link?via=provider&redirect=%2Fauthorize%2Freq-1",
    ],
  ])(
    "carries the page the sign-in was going to through a link %s left",
    (_label, via, landing) => {
      setPendingSsoLink(via);

      expect(landingAfterSignIn("/authorize/req-1")).toBe(landing);
    },
  );

  it("lands where it was going once the link is forgotten", () => {
    setPendingSsoLink();
    clearPendingSsoLink();

    expect(landingAfterSignIn("/dashboard")).toBe("/dashboard");
  });
});

describe("signInPathFrom", () => {
  it("returns to the page the visitor asked for", () => {
    expect(signInPathFrom("/devices", "?page=2")).toBe(
      `/login?redirect=${encodeURIComponent("/devices?page=2")}`,
    );
  });

  it.each([
    ["the root", "/", ""],
    ["the sign-in page", "/login", "?redirect=%2Fdevices"],
  ])("gives %s no return path", (_label, pathname, search) => {
    expect(signInPathFrom(pathname, search)).toBe("/login");
  });
});

import { afterEach, beforeEach, vi } from "vitest";
import { defaultConfig, getConfig } from "@/env";

/**
 * withTagManager runs the enclosing describe's tests on cloud with a Tag Manager container
 * configured, and clears after each what the container leaves behind: the cookie choice, the data
 * layer, the script and the space the banner reserved.
 */
export function withTagManager() {
  beforeEach(() => {
    vi.mocked(getConfig).mockReturnValue({
      ...defaultConfig,
      edition: "cloud",
      tagManagerId: "GTM-TEST",
    });
  });

  afterEach(() => {
    vi.mocked(getConfig).mockReturnValue(defaultConfig);
    localStorage.clear();
    delete window.dataLayer;
    document.head.innerHTML = "";
    document.body.style.paddingBottom = "";
  });
}

/** tagManagerScripts is every Tag Manager container script on the page. */
export function tagManagerScripts() {
  return document.querySelectorAll(
    'script[src*="googletagmanager.com/gtm.js"]',
  );
}

/** signUpsPushed is every sign_up the page pushed onto the data layer. */
export function signUpsPushed() {
  return (window.dataLayer ?? []).filter(
    (e) => (e as { event?: unknown }).event === "sign_up",
  );
}

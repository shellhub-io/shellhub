import { getConfig } from "@/env";
import { features } from "@/edition";

/** CookieChoice is what a visitor answered on the cookie banner. */
export type CookieChoice = "granted" | "denied";

const CHOICE_KEY = "cookie-consent";
const CHOICE_PARAM = "consent";

declare global {
  interface Window {
    dataLayer?: Record<string, unknown>[];
  }
}

function isChoice(value: unknown): value is CookieChoice {
  return value === "granted" || value === "denied";
}

/**
 * cookieChoice is the visitor's answer to the cookie banner, kept under the same key the website
 * uses, or null when they have not answered or the browser keeps no storage.
 */
export function cookieChoice(): CookieChoice | null {
  try {
    const stored = localStorage.getItem(CHOICE_KEY);
    return isChoice(stored) ? stored : null;
  } catch {
    return null;
  }
}

/**
 * saveCookieChoice keeps the visitor's answer to the cookie banner. A browser that keeps no
 * storage loses it: cookieChoice still reports null, so loadTagManager loads nothing even after an
 * acceptance, and the banner asks again wherever it next renders.
 */
export function saveCookieChoice(choice: CookieChoice): void {
  try {
    localStorage.setItem(CHOICE_KEY, choice);
  } catch {
    return;
  }
}

/**
 * adoptCookieChoiceFromUrl keeps the choice the website passed in the `consent` parameter of a
 * link to the sign-up and drops the parameter from the address, so a shared link does not carry
 * it. A rejection always wins, so withdrawing consent on the website holds here too; an
 * acceptance counts only when the visitor has not chosen on the console; any other value is
 * ignored. A console that does not measure sign-ups leaves the address and storage alone. It runs
 * once at startup, before the router reads the address.
 */
export function adoptCookieChoiceFromUrl(): void {
  if (!measuresSignUps()) return;

  const url = new URL(window.location.href);
  const passed = url.searchParams.get(CHOICE_PARAM);
  if (passed === null) return;

  if (passed === "denied" || (passed === "granted" && cookieChoice() === null)) {
    saveCookieChoice(passed);
  }

  url.searchParams.delete(CHOICE_PARAM);
  window.history.replaceState(window.history.state, "", url);
}

/**
 * measuresSignUps says whether this console measures sign-ups at all: only ShellHub Cloud, and
 * only with a Tag Manager container configured. Community and Enterprise never do.
 */
export function measuresSignUps(): boolean {
  return features().marketingTags && getConfig().tagManagerId !== "";
}

/**
 * loadTagManager adds the Tag Manager container to the page once, when measuresSignUps holds and
 * the visitor accepted cookies, and says whether it is on the page.
 */
export function loadTagManager(): boolean {
  if (!measuresSignUps() || cookieChoice() !== "granted") return false;

  const id = getConfig().tagManagerId;
  const src = `https://www.googletagmanager.com/gtm.js?id=${encodeURIComponent(id)}`;
  if (document.querySelector(`script[src="${src}"]`)) return true;

  window.dataLayer = window.dataLayer ?? [];
  window.dataLayer.push({ "gtm.start": Date.now(), event: "gtm.js" });

  const script = document.createElement("script");
  script.async = true;
  script.src = src;
  document.head.appendChild(script);

  return true;
}

/**
 * reportSignUp sends sign_up for an account just created through method ("email" or the
 * provider's name), loading Tag Manager first when it is not on the page yet. It sends nothing
 * when loadTagManager refuses: off Cloud, without a container ID, or without consent.
 */
export function reportSignUp(method: string): void {
  if (!loadTagManager()) return;
  window.dataLayer?.push({ event: "sign_up", method });
}

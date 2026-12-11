import { getConfig } from "@/env";
import { features } from "@/edition";

/**
 * ConsentPurpose is a purpose the console asks cookie consent for: analytics, which grants Google
 * Analytics its storage, and marketing, which grants the ad tags theirs.
 */
export type ConsentPurpose = "analytics" | "marketing";

/** purposes is every purpose the console asks consent for; "Accept all" accepts these. */
export const purposes: readonly ConsentPurpose[] = ["analytics", "marketing"];

const CHOICE_KEY = "cookie-consent";
const CHOICE_PARAM = "consent";

declare global {
  interface Window {
    dataLayer?: unknown[];
  }
}

function isPurpose(value: string): value is ConsentPurpose {
  return purposes.includes(value as ConsentPurpose);
}

/**
 * parseCookieChoice reads a cookie choice in the form the website passes and the console stores:
 * the accepted purposes joined by commas, or "none". It also reads the all-or-nothing answers the
 * banners gave before purposes existed, "granted" as every purpose and "denied" as none. Anything
 * else, an unknown purpose included, is null.
 */
export function parseCookieChoice(
  value: string | null,
): ConsentPurpose[] | null {
  if (value === null || value === "") return null;
  if (value === "granted") return [...purposes];
  if (value === "denied" || value === "none") return [];
  const parts = value.split(",");
  if (!parts.every(isPurpose)) return null;
  return purposes.filter((p) => parts.includes(p));
}

function encodeCookieChoice(accepted: readonly ConsentPurpose[]): string {
  const known = purposes.filter((p) => accepted.includes(p));
  return known.length > 0 ? known.join(",") : "none";
}

/**
 * cookieChoice is the purposes the visitor accepted on the cookie banner, kept under the same key
 * the website used before it kept its own, or null when they have not answered or the browser
 * keeps no storage.
 */
export function cookieChoice(): ConsentPurpose[] | null {
  try {
    return parseCookieChoice(localStorage.getItem(CHOICE_KEY));
  } catch {
    return null;
  }
}

/**
 * saveCookieChoice keeps the purposes the visitor accepted. A browser that keeps no storage loses
 * them: cookieChoice still reports null, so loadTagManager loads nothing even after an acceptance,
 * and the banner asks again wherever it next renders.
 */
export function saveCookieChoice(accepted: readonly ConsentPurpose[]): void {
  try {
    localStorage.setItem(CHOICE_KEY, encodeCookieChoice(accepted));
  } catch {
    return;
  }
}

/**
 * adoptCookieChoiceFromUrl keeps the choice the website passed in the `consent` parameter of a
 * link to the sign-up and drops the parameter from the address, so a shared link does not carry
 * it. With no choice kept on the console the passed one is kept as it is; otherwise only the
 * purposes both accepted stay, so withdrawing a purpose on the website holds here too, and a
 * purpose refused on the console stays refused. A value parseCookieChoice cannot read is ignored.
 * A console that does not measure sign-ups leaves the address and storage alone. It runs once at
 * startup, before the router reads the address.
 */
export function adoptCookieChoiceFromUrl(): void {
  if (!measuresSignUps()) return;

  const url = new URL(window.location.href);
  const raw = url.searchParams.get(CHOICE_PARAM);
  if (raw === null) return;

  const passed = parseCookieChoice(raw);
  if (passed !== null) {
    const kept = cookieChoice();
    saveCookieChoice(
      kept === null ? passed : passed.filter((p) => kept.includes(p)),
    );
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

function gtag(..._args: unknown[]): void {
  // eslint-disable-next-line prefer-rest-params -- Consent Mode commands must reach the data layer as the arguments object, as gtag.js pushes them
  (window.dataLayer ??= []).push(arguments);
}

function consentState(granted: boolean): "granted" | "denied" {
  return granted ? "granted" : "denied";
}

/**
 * loadTagManager adds the Tag Manager container to the page once, when measuresSignUps holds and
 * the visitor accepted at least one purpose, and says whether it is on the page. Before the
 * container it sets Google Consent Mode: every signal denied by default, then analytics_storage
 * granted for analytics and the three ad signals granted for marketing, so each tag sees only
 * what the visitor allowed.
 */
export function loadTagManager(): boolean {
  const accepted = cookieChoice();
  if (!measuresSignUps() || accepted === null || accepted.length === 0) {
    return false;
  }

  const id = getConfig().tagManagerId;
  const src = `https://www.googletagmanager.com/gtm.js?id=${encodeURIComponent(id)}`;
  if (document.querySelector(`script[src="${src}"]`)) return true;

  const ads = consentState(accepted.includes("marketing"));
  gtag("consent", "default", {
    analytics_storage: "denied",
    ad_storage: "denied",
    ad_user_data: "denied",
    ad_personalization: "denied",
  });
  gtag("set", "ads_data_redaction", true);
  gtag("consent", "update", {
    analytics_storage: consentState(accepted.includes("analytics")),
    ad_storage: ads,
    ad_user_data: ads,
    ad_personalization: ads,
  });
  (window.dataLayer ??= []).push({ "gtm.start": Date.now(), event: "gtm.js" });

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

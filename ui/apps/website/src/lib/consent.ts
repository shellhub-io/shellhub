/**
 * consentCategories are the optional purposes a visitor chooses on the cookie banner. The
 * essential storage that remembers the choice itself is always on and is not one of them.
 */
export const consentCategories = ["analytics", "marketing", "chat"] as const;

/** ConsentCategory is one optional purpose on the cookie banner. */
export type ConsentCategory = (typeof consentCategories)[number];

/**
 * consentStorageKey is the localStorage key under which the banner keeps the visitor's choice, as
 * the JSON the consent library writes.
 */
export const consentStorageKey = "shellhub-consent";

/**
 * legacyConsentKey held the all-or-nothing choice of the banner this one replaced, "granted" or
 * "denied". The banner reads it once to carry an earlier answer over, then removes it.
 */
export const legacyConsentKey = "cookie-consent";

/**
 * consentRevision numbers the set of purposes the banner asks about. Raising it asks every visitor
 * again, which a new purpose requires.
 */
export const consentRevision = 1;

/** ConsentMode is the Google Consent Mode state for a set of accepted purposes. */
export interface ConsentMode {
  analytics_storage: "granted" | "denied";
  ad_storage: "granted" | "denied";
  ad_user_data: "granted" | "denied";
  ad_personalization: "granted" | "denied";
}

/**
 * isCategory says whether value is one of the optional purposes. It is false for "necessary", which
 * the consent library stores alongside them, and for anything that is not a string.
 */
export function isCategory(value: unknown): value is ConsentCategory {
  return consentCategories.includes(value as ConsentCategory);
}

/**
 * acceptedCategories reads the optional purposes the visitor accepted, or null when they have not
 * chosen yet, the stored value is unreadable, the browser keeps no storage, or the stored choice
 * no longer holds: answered on another revision of the banner, or past its expiry. The banner
 * asks again in those cases, and until the visitor answers, nothing acts on the old choice.
 */
export function acceptedCategories(): ConsentCategory[] | null {
  try {
    const stored = localStorage.getItem(consentStorageKey);
    if (stored === null) return null;
    const parsed: unknown = JSON.parse(stored);
    if (typeof parsed !== "object" || parsed === null) return null;
    const { categories, revision, expirationTime } = parsed as {
      categories?: unknown;
      revision?: unknown;
      expirationTime?: unknown;
    };
    if (!Array.isArray(categories)) return null;
    if (revision !== consentRevision) return null;
    if (typeof expirationTime !== "number" || expirationTime <= Date.now()) {
      return null;
    }
    return categories.filter(isCategory);
  } catch {
    return null;
  }
}

/**
 * accepted says whether the visitor accepted category. It returns false when the visitor has not
 * chosen yet, the stored choice is unreadable, or the browser keeps no storage.
 */
export function accepted(category: ConsentCategory): boolean {
  return acceptedCategories()?.includes(category) ?? false;
}

const measuredCategories: readonly ConsentCategory[] = [
  "analytics",
  "marketing",
];

/**
 * loadsTagManager says whether categories call for Google Tag Manager: analytics or marketing
 * accepted. The chat does not go through it.
 */
export function loadsTagManager(
  categories: readonly ConsentCategory[],
): boolean {
  return categories.some((c) => measuredCategories.includes(c));
}

/**
 * consentModeOf maps accepted categories to Consent Mode: analytics grants analytics_storage, and
 * marketing grants the three ad signals together.
 */
export function consentModeOf(
  categories: readonly ConsentCategory[],
): ConsentMode {
  const state = (on: boolean) => (on ? "granted" : "denied");
  const ads = state(categories.includes("marketing"));
  return {
    analytics_storage: state(categories.includes("analytics")),
    ad_storage: ads,
    ad_user_data: ads,
    ad_personalization: ads,
  };
}

/**
 * consentParam encodes the purposes the console measures, analytics and marketing, for the
 * `consent` parameter of a link to the Cloud sign-up: "granted" when the visitor accepted both,
 * "denied" when they accepted neither, and otherwise the accepted one. The two words are the ones
 * a console from before purposes understands, so a full acceptance or refusal reaches any console.
 */
export function consentParam(categories: readonly ConsentCategory[]): string {
  const measured = measuredCategories.filter((c) => categories.includes(c));
  if (measured.length === 0) return "denied";
  if (measured.length === measuredCategories.length) return "granted";
  return measured.join(",");
}

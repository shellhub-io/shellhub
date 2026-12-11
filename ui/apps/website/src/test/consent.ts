import {
  consentCategories,
  consentRevision,
  consentStorageKey,
  type ConsentCategory,
} from "@/lib/consent";

/**
 * storeConsent stores a cookie choice accepting categories in the form the banner writes it, as
 * if the visitor had answered the banner, valid for a year.
 */
export function storeConsent(categories: readonly ConsentCategory[]): void {
  const now = Date.now();
  localStorage.setItem(
    consentStorageKey,
    JSON.stringify({
      categories: ["necessary", ...categories],
      revision: consentRevision,
      data: null,
      consentTimestamp: new Date(now).toISOString(),
      lastConsentTimestamp: new Date(now).toISOString(),
      consentId: "0b6c3c8e-7f0a-4d6e-9a51-2f4c9d1e8a77",
      services: {},
      expirationTime: now + 365 * 24 * 60 * 60 * 1000,
    }),
  );
}

/** acceptAll stores a cookie choice accepting every purpose. */
export function acceptAll(): void {
  storeConsent(consentCategories);
}

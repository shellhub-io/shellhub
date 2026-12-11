import { locales, type Locale } from "../paraglide/runtime";
import { consentCategories, isCategory, type ConsentCategory } from "./consent";

/**
 * ConsentRecord is what the site keeps as proof of a visitor's cookie choice: the random id the
 * banner gave this browser, the purposes accepted, the banner revision answered, the page language
 * and the path the choice was made on. It holds nothing that identifies the visitor, no IP address
 * and no user agent.
 */
export interface ConsentRecord {
  consent_id: string;
  categories: ConsentCategory[];
  revision: number;
  language: Locale;
  page: string;
}

const consentIdPattern =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
const maxPageLength = 200;
const maxRevision = 1000;

/**
 * consentRecordEndpoint is the path of the Pages Function that stores a ConsentRecord.
 */
export const consentRecordEndpoint = "/api/consent";

function isCategoryList(value: unknown): value is ConsentCategory[] {
  return (
    Array.isArray(value) &&
    value.length <= consentCategories.length &&
    new Set(value).size === value.length &&
    value.every(isCategory)
  );
}

/**
 * parseConsentRecord returns body as a ConsentRecord when every field is present and within
 * bounds: a lowercase UUID, distinct known purposes, a whole revision from 0 to 1000, a site
 * locale, and a path of at most 200 characters starting with "/". It returns null for anything
 * else, so the endpoint stores only what the banner itself sends.
 */
export function parseConsentRecord(body: unknown): ConsentRecord | null {
  if (typeof body !== "object" || body === null) return null;
  const { consent_id, categories, revision, language, page } = body as Record<
    string,
    unknown
  >;
  if (typeof consent_id !== "string" || !consentIdPattern.test(consent_id)) {
    return null;
  }
  if (!isCategoryList(categories)) return null;
  if (
    typeof revision !== "number" ||
    !Number.isInteger(revision) ||
    revision < 0 ||
    revision > maxRevision
  ) {
    return null;
  }
  if (!locales.includes(language as Locale)) return null;
  if (
    typeof page !== "string" ||
    !page.startsWith("/") ||
    page.length > maxPageLength
  ) {
    return null;
  }
  return {
    consent_id,
    categories,
    revision,
    language: language as Locale,
    page,
  };
}

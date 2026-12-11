import * as CookieConsent from "vanilla-cookieconsent";
import { cookieSettingsHash } from "@/links";
import type { Locale } from "@/lib/locale";
import {
  consentCategories,
  consentModeOf,
  consentRevision,
  consentStorageKey,
  legacyConsentKey,
  loadsTagManager,
  type ConsentCategory,
} from "@/lib/consent";
import { consentRecordEndpoint, type ConsentRecord } from "@/lib/consentRecord";

/** BannerOptions configures the cookie banner for one page. */
export interface BannerOptions {
  locale: Locale;
  translation: CookieConsent.Translation;
  gtmId?: string;
  chatwoot?: { url: string; token: string };
  record: boolean;
}

declare global {
  interface Window {
    chatwootSDK?: {
      run(options: { websiteToken: string; baseUrl: string }): void;
    };
  }
}

const deniedEverywhere = consentModeOf([]);

function gtag(..._args: unknown[]): void {
  // eslint-disable-next-line prefer-rest-params -- Consent Mode commands must reach the data layer as the arguments object, as gtag.js pushes them
  (window.dataLayer ??= []).push(arguments);
}

function loadScript(src: string, onload?: () => void): void {
  const script = document.createElement("script");
  script.async = true;
  script.src = src;
  if (onload) script.onload = onload;
  document.head.appendChild(script);
}

function acceptedNow(): ConsentCategory[] {
  const { acceptedCategories } = CookieConsent.getUserPreferences();
  return consentCategories.filter((c) => acceptedCategories.includes(c));
}

function takeLegacyChoice(): string | null {
  try {
    const choice = localStorage.getItem(legacyConsentKey);
    localStorage.removeItem(legacyConsentKey);
    return choice;
  } catch {
    return null;
  }
}

/**
 * startCookieBanner runs the consent library and loads what the visitor allowed. Google Tag
 * Manager loads once analytics or marketing is accepted, after a Consent Mode default that denies
 * everything and an update to the accepted state; the support chat loads once chat is accepted. A
 * later grant updates Consent Mode in place, while revoking a purpose whose script already loaded
 * reloads the page, since a loaded tag cannot be unloaded.
 *
 * A visitor who answered the banner this one replaced keeps that answer: "granted" becomes every
 * purpose and "denied" none. A visitor with no answer sees the banner. A link ending in
 * cookieSettingsHash, or a page opened with it, shows the preferences instead.
 *
 * With record set, every first choice and every change is sent to consentRecordEndpoint as a
 * ConsentRecord, by beacon, so a failed send never delays the page.
 */
export async function startCookieBanner(options: BannerOptions): Promise<void> {
  let tagManagerLoaded = false;
  let chatLoaded = false;
  let current: ConsentCategory[] = [];

  const apply = (categories: ConsentCategory[]) => {
    const revoked = current.filter((c) => !categories.includes(c));
    const revokedLoaded =
      (tagManagerLoaded && loadsTagManager(revoked)) ||
      (chatLoaded && revoked.includes("chat"));
    current = categories;
    if (revokedLoaded) {
      location.reload();
      return;
    }

    if (options.gtmId && loadsTagManager(categories)) {
      if (!tagManagerLoaded) {
        tagManagerLoaded = true;
        gtag("consent", "default", deniedEverywhere);
        gtag("set", "ads_data_redaction", true);
        gtag("consent", "update", consentModeOf(categories));
        window.dataLayer?.push({ "gtm.start": Date.now(), event: "gtm.js" });
        loadScript(
          `https://www.googletagmanager.com/gtm.js?id=${encodeURIComponent(options.gtmId)}`,
        );
      } else {
        gtag("consent", "update", consentModeOf(categories));
      }
    }

    const { chatwoot } = options;
    if (chatwoot && categories.includes("chat") && !chatLoaded) {
      chatLoaded = true;
      loadScript(`${chatwoot.url}/packs/js/sdk.js`, () => {
        window.chatwootSDK?.run({
          websiteToken: chatwoot.token,
          baseUrl: chatwoot.url,
        });
      });
    }
  };

  const sendRecord = () => {
    if (!options.record) return;
    const cookie = CookieConsent.getCookie();
    const body: ConsentRecord = {
      consent_id: cookie.consentId,
      categories: acceptedNow(),
      revision: cookie.revision,
      language: options.locale,
      page: location.pathname,
    };
    navigator.sendBeacon(
      consentRecordEndpoint,
      new Blob([JSON.stringify(body)], { type: "application/json" }),
    );
  };

  await CookieConsent.run({
    autoShow: false,
    revision: consentRevision,
    cookie: {
      name: consentStorageKey,
      useLocalStorage: true,
      expiresAfterDays: 365,
    },
    guiOptions: {
      consentModal: {
        layout: "box",
        position: "bottom left",
        equalWeightButtons: true,
      },
      preferencesModal: { layout: "box", equalWeightButtons: true },
    },
    categories: {
      necessary: { enabled: true, readOnly: true },
      analytics: { autoClear: { cookies: [{ name: /^_ga/ }] } },
      marketing: {
        autoClear: {
          cookies: [
            { name: "_gcl_au" },
            { name: "_rdt_uuid" },
            { name: "li_fat_id" },
          ],
        },
      },
      chat: { autoClear: { cookies: [{ name: /^cw_/ }] } },
    },
    language: {
      default: options.locale,
      translations: { [options.locale]: options.translation },
    },
    onFirstConsent: sendRecord,
    onConsent: () => apply(acceptedNow()),
    onChange: () => {
      sendRecord();
      apply(acceptedNow());
    },
  });

  if (!CookieConsent.validConsent()) {
    const legacy = takeLegacyChoice();
    if (legacy === "granted") CookieConsent.acceptCategory("all");
    else if (legacy === "denied") CookieConsent.acceptCategory([]);
    else CookieConsent.show(true);
  }

  if (location.hash === cookieSettingsHash) CookieConsent.showPreferences();

  document.addEventListener("click", (e) => {
    const link =
      e.target instanceof Element
        ? e.target.closest(`a[href$="${cookieSettingsHash}"]`)
        : null;
    if (!link) return;
    e.preventDefault();
    CookieConsent.showPreferences();
  });
}

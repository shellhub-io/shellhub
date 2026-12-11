import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import * as CookieConsent from "vanilla-cookieconsent";
import {
  acceptedCategories,
  legacyConsentKey,
  type ConsentCategory,
} from "@/lib/consent";
import { storeConsent } from "@/test/consent";
import { startCookieBanner } from "../cookieBanner";

const translation = {
  consentModal: { title: "Cookies on shellhub.io" },
  preferencesModal: {
    title: "Cookie preferences",
    savePreferencesBtn: "Save my choice",
    sections: [
      { title: "Analytics", linkedCategory: "analytics" },
      { title: "Support chat", linkedCategory: "chat" },
    ],
  },
};

async function start(record = false) {
  await startCookieBanner({
    locale: "en",
    translation,
    gtmId: "GTM-TEST",
    chatwoot: { url: "https://chat.example", token: "token" },
    record,
  });
}

function loaded(prefix: string) {
  return [...document.querySelectorAll("script")]
    .map((s) => s.src)
    .filter((src) => src.startsWith(prefix));
}

function consentCommands() {
  return (window.dataLayer ?? [])
    .map((entry) => Array.from(entry as ArrayLike<unknown>))
    .filter((args) => args[0] === "consent");
}

describe("startCookieBanner", () => {
  let beacon: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    beacon = vi.fn(() => true);
    Object.defineProperty(navigator, "sendBeacon", {
      value: beacon,
      configurable: true,
    });
  });

  afterEach(() => {
    CookieConsent.reset(true);
    localStorage.clear();
    delete window.dataLayer;
    document.head.innerHTML = "";
    document.body.innerHTML = "";
    document.documentElement.className = "";
  });

  it("loads Tag Manager after denying every signal by default and granting the accepted ones", async () => {
    storeConsent(["analytics"]);

    await start();

    expect(loaded("https://www.googletagmanager.com/gtm.js")).toHaveLength(1);
    expect(consentCommands()).toEqual([
      [
        "consent",
        "default",
        {
          analytics_storage: "denied",
          ad_storage: "denied",
          ad_user_data: "denied",
          ad_personalization: "denied",
        },
      ],
      [
        "consent",
        "update",
        {
          analytics_storage: "granted",
          ad_storage: "denied",
          ad_user_data: "denied",
          ad_personalization: "denied",
        },
      ],
    ]);
    expect(loaded("https://chat.example")).toHaveLength(0);
  });

  it.each<[string, ConsentCategory[], number]>([
    ["only the chat", ["chat"], 1],
    ["nothing", [], 0],
  ])(
    "leaves Tag Manager off when the visitor accepted %s",
    async (_, categories, chatScripts) => {
      storeConsent(categories);

      await start();

      expect(loaded("https://www.googletagmanager.com")).toHaveLength(0);
      expect(loaded("https://chat.example")).toHaveLength(chatScripts);
    },
  );

  it.each<[string, ConsentCategory[]]>([
    ["granted", ["analytics", "marketing", "chat"]],
    ["denied", []],
  ])(
    "carries an earlier %s answer over as the accepted purposes and drops it",
    async (legacy, categories) => {
      localStorage.setItem(legacyConsentKey, legacy);

      await start();

      expect(acceptedCategories()).toEqual(categories);
      expect(localStorage.getItem(legacyConsentKey)).toBeNull();
      expect(
        screen.queryByRole("region", { name: "Cookies on shellhub.io" }),
      ).not.toBeInTheDocument();
    },
  );

  async function acceptAnalyticsLater() {
    storeConsent(["chat"]);
    await start(true);
    document.body.insertAdjacentHTML(
      "beforeend",
      '<a href="/legal/privacy-policy#cookie-settings">Cookie settings</a>',
    );
    const user = userEvent.setup();

    await user.click(screen.getByRole("link", { name: "Cookie settings" }));
    await user.click(screen.getByRole("checkbox", { name: "Analytics" }));
    await user.click(screen.getByRole("button", { name: "Save my choice" }));
  }

  it("loads Tag Manager when the visitor later accepts analytics", async () => {
    await acceptAnalyticsLater();

    await vi.waitFor(() =>
      expect(loaded("https://www.googletagmanager.com/gtm.js")).toHaveLength(1),
    );
  });

  it("records a choice the visitor changes later", async () => {
    await acceptAnalyticsLater();

    await vi.waitFor(() => expect(beacon).toHaveBeenCalledTimes(1));
  });

  it("shows the banner to a visitor who has not chosen", async () => {
    await start();

    expect(
      screen.getByRole("region", { name: "Cookies on shellhub.io" }),
    ).toBeInTheDocument();
  });

  it("records the first choice without identifying the visitor", async () => {
    localStorage.setItem(legacyConsentKey, "denied");

    await start(true);

    expect(beacon).toHaveBeenCalledTimes(1);
    const [endpoint, blob] = beacon.mock.calls[0] as [string, Blob];
    expect(endpoint).toBe("/api/consent");
    const body = JSON.parse(await blob.text()) as Record<string, unknown>;
    expect(Object.keys(body).sort()).toEqual([
      "categories",
      "consent_id",
      "language",
      "page",
      "revision",
    ]);
    expect(body).toMatchObject({
      categories: [],
      revision: 1,
      language: "en",
      page: "/",
    });
  });

  it("records nothing when recording is off", async () => {
    localStorage.setItem(legacyConsentKey, "granted");

    await start(false);

    expect(beacon).not.toHaveBeenCalled();
  });
});

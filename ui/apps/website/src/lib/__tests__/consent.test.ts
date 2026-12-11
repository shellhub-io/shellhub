import { afterEach, describe, expect, it } from "vitest";
import { storeConsent } from "@/test/consent";
import {
  acceptedCategories,
  consentModeOf,
  consentRevision,
  consentStorageKey,
  type ConsentCategory,
  type ConsentMode,
} from "../consent";

describe("acceptedCategories", () => {
  afterEach(() => localStorage.clear());

  it("reads the optional purposes the banner stored, leaving out the essential one", () => {
    storeConsent(["analytics", "chat"]);

    expect(acceptedCategories()).toEqual(["analytics", "chat"]);
  });

  it("is null before the visitor chose", () => {
    expect(acceptedCategories()).toBeNull();
  });

  it.each(["granted", "{", '{"categories":"analytics"}'])(
    "is null for a stored value it cannot read, %j",
    (stored) => {
      localStorage.setItem(consentStorageKey, stored);

      expect(acceptedCategories()).toBeNull();
    },
  );

  it.each([
    ["answered on another revision", { revision: consentRevision + 1 }],
    ["past its expiry", { expirationTime: Date.now() - 1 }],
  ])("is null for a choice %s", (_, change) => {
    storeConsent(["analytics"]);
    const stored = JSON.parse(localStorage.getItem(consentStorageKey) ?? "{}");
    localStorage.setItem(
      consentStorageKey,
      JSON.stringify({ ...stored, ...change }),
    );

    expect(acceptedCategories()).toBeNull();
  });
});

describe("consentModeOf", () => {
  it.each<[ConsentCategory[], ConsentMode]>([
    [
      ["analytics"],
      {
        analytics_storage: "granted",
        ad_storage: "denied",
        ad_user_data: "denied",
        ad_personalization: "denied",
      },
    ],
    [
      ["marketing", "chat"],
      {
        analytics_storage: "denied",
        ad_storage: "granted",
        ad_user_data: "granted",
        ad_personalization: "granted",
      },
    ],
    [
      [],
      {
        analytics_storage: "denied",
        ad_storage: "denied",
        ad_user_data: "denied",
        ad_personalization: "denied",
      },
    ],
  ])("maps %j to its Consent Mode", (categories, mode) => {
    expect(consentModeOf(categories)).toEqual(mode);
  });
});

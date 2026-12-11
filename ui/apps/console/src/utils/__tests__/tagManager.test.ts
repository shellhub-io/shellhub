import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defaultConfig, getConfig, type Edition } from "@/env";
import { signUpsPushed, tagManagerScripts } from "@/tests/tagManager";
import {
  adoptCookieChoiceFromUrl,
  cookieChoice,
  loadTagManager,
  reportSignUp,
  parseCookieChoice,
  saveCookieChoice,
  type ConsentPurpose,
} from "../tagManager";

function configure(edition: Edition, tagManagerId = "GTM-TEST") {
  vi.mocked(getConfig).mockReturnValue({
    ...defaultConfig,
    edition,
    tagManagerId,
  });
}

beforeEach(() => {
  configure("cloud");
});

afterEach(() => {
  localStorage.clear();
  delete window.dataLayer;
  document.head.innerHTML = "";
  window.history.replaceState(null, "", "/");
});

describe("parseCookieChoice", () => {
  it.each<[string | null, ConsentPurpose[] | null]>([
    ["analytics,marketing", ["analytics", "marketing"]],
    ["marketing,analytics", ["analytics", "marketing"]],
    ["analytics", ["analytics"]],
    ["none", []],
    ["granted", ["analytics", "marketing"]],
    ["denied", []],
    ["analytics,chat", null],
    ["maybe", null],
    ["", null],
    [null, null],
  ])("reads %j as %j", (value, purposes) => {
    expect(parseCookieChoice(value)).toEqual(purposes);
  });
});

describe("loadTagManager", () => {
  it("loads the container once on cloud after the visitor accepted a purpose", () => {
    saveCookieChoice(["analytics"]);

    expect(loadTagManager()).toBe(true);
    expect(loadTagManager()).toBe(true);

    const scripts = tagManagerScripts();
    expect(scripts).toHaveLength(1);
    expect(
      new URL((scripts[0] as HTMLScriptElement).src).searchParams.get("id"),
    ).toBe("GTM-TEST");
  });

  it("denies every Consent Mode signal by default, then grants only what the visitor accepted", () => {
    saveCookieChoice(["marketing"]);

    loadTagManager();

    const consent = (window.dataLayer ?? [])
      .map((entry) => Array.from(entry as ArrayLike<unknown>))
      .filter((args) => args[0] === "consent");
    expect(consent).toEqual([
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
          analytics_storage: "denied",
          ad_storage: "granted",
          ad_user_data: "granted",
          ad_personalization: "granted",
        },
      ],
    ]);
  });

  it.each<[string, Edition, string, ConsentPurpose[]]>([
    ["on community", "community", "GTM-TEST", ["analytics", "marketing"]],
    ["on enterprise", "enterprise", "GTM-TEST", ["analytics", "marketing"]],
    ["without a container ID", "cloud", "", ["analytics", "marketing"]],
    ["after the visitor rejected every purpose", "cloud", "GTM-TEST", []],
  ])("loads nothing %s", (_, edition, id, accepted) => {
    configure(edition, id);
    saveCookieChoice(accepted);

    expect(loadTagManager()).toBe(false);
    expect(tagManagerScripts()).toHaveLength(0);
  });

  it("loads nothing before the visitor chose", () => {
    expect(loadTagManager()).toBe(false);
    expect(tagManagerScripts()).toHaveLength(0);
  });
});

describe("adoptCookieChoiceFromUrl", () => {
  it("keeps the choice the website passed and drops it from the address", () => {
    window.history.replaceState(null, "", "/sign-up?consent=analytics&_gl=abc");

    adoptCookieChoiceFromUrl();

    expect(cookieChoice()).toEqual(["analytics"]);
    expect(window.location.search).toBe("?_gl=abc");
  });

  it("keeps a choice passed in the old all-or-nothing form", () => {
    window.history.replaceState(null, "", "/sign-up?consent=granted");

    adoptCookieChoiceFromUrl();

    expect(cookieChoice()).toEqual(["analytics", "marketing"]);
  });

  it("takes a withdrawal made later on the website over an acceptance kept on the console", () => {
    saveCookieChoice(["analytics", "marketing"]);
    window.history.replaceState(null, "", "/sign-up?consent=analytics");

    adoptCookieChoiceFromUrl();

    expect(cookieChoice()).toEqual(["analytics"]);
  });

  it("keeps a purpose refused on the console refused despite the address", () => {
    saveCookieChoice(["analytics"]);
    window.history.replaceState(
      null,
      "",
      "/sign-up?consent=analytics,marketing",
    );

    adoptCookieChoiceFromUrl();

    expect(cookieChoice()).toEqual(["analytics"]);
    expect(window.location.search).toBe("");
  });

  it("leaves the address alone on a console that does not measure sign-ups", () => {
    configure("community");
    window.history.replaceState(null, "", "/sign-up?consent=analytics");

    adoptCookieChoiceFromUrl();

    expect(cookieChoice()).toBeNull();
    expect(window.location.search).toBe("?consent=analytics");
  });

  it("ignores a value that is not a choice", () => {
    window.history.replaceState(null, "", "/sign-up?consent=maybe");

    adoptCookieChoiceFromUrl();

    expect(cookieChoice()).toBeNull();
  });

  it("drops a consent value that is not a choice from the address", () => {
    window.history.replaceState(null, "", "/sign-up?consent=maybe");

    adoptCookieChoiceFromUrl();

    expect(window.location.search).toBe("");
  });
});

describe("reportSignUp", () => {
  it("loads the container and pushes sign_up once the visitor accepted a purpose", () => {
    saveCookieChoice(["analytics", "marketing"]);

    reportSignUp("github");

    expect(tagManagerScripts()).toHaveLength(1);
    expect(signUpsPushed()).toEqual([
      expect.objectContaining({ event: "sign_up", method: "github" }),
    ]);
  });

  it("reports nothing without consent", () => {
    reportSignUp("email");

    expect(signUpsPushed()).toEqual([]);
    expect(tagManagerScripts()).toHaveLength(0);
  });
});

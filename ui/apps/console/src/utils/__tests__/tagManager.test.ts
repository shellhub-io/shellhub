import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defaultConfig, getConfig, type Edition } from "@/env";
import { signUpsPushed, tagManagerScripts } from "@/tests/tagManager";
import {
  adoptCookieChoiceFromUrl,
  cookieChoice,
  loadTagManager,
  reportSignUp,
  saveCookieChoice,
  type CookieChoice,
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

describe("loadTagManager", () => {
  it("loads the container once on cloud after the visitor accepted cookies", () => {
    saveCookieChoice("granted");

    expect(loadTagManager()).toBe(true);
    expect(loadTagManager()).toBe(true);

    const scripts = tagManagerScripts();
    expect(scripts).toHaveLength(1);
    expect(
      new URL((scripts[0] as HTMLScriptElement).src).searchParams.get("id"),
    ).toBe("GTM-TEST");
  });

  it.each<[string, Edition, string, CookieChoice]>([
    ["on community", "community", "GTM-TEST", "granted"],
    ["on enterprise", "enterprise", "GTM-TEST", "granted"],
    ["without a container ID", "cloud", "", "granted"],
    ["after the visitor rejected cookies", "cloud", "GTM-TEST", "denied"],
  ])("loads nothing %s", (_, edition, id, choice) => {
    configure(edition, id);
    saveCookieChoice(choice);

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
    window.history.replaceState(null, "", "/sign-up?consent=granted&_gl=abc");

    adoptCookieChoiceFromUrl();

    expect(cookieChoice()).toBe("granted");
    expect(window.location.search).toBe("?_gl=abc");
  });

  it("takes a rejection made later on the website over an acceptance kept on the console", () => {
    saveCookieChoice("granted");
    window.history.replaceState(null, "", "/sign-up?consent=denied");

    adoptCookieChoiceFromUrl();

    expect(cookieChoice()).toBe("denied");
  });

  it("keeps a rejection made on the console over an acceptance in the address", () => {
    saveCookieChoice("denied");
    window.history.replaceState(null, "", "/sign-up?consent=granted");

    adoptCookieChoiceFromUrl();

    expect(cookieChoice()).toBe("denied");
    expect(window.location.search).toBe("");
  });

  it("leaves the address alone on a console that does not measure sign-ups", () => {
    configure("community");
    window.history.replaceState(null, "", "/sign-up?consent=granted");

    adoptCookieChoiceFromUrl();

    expect(cookieChoice()).toBeNull();
    expect(window.location.search).toBe("?consent=granted");
  });

  it("ignores a value that is not a choice", () => {
    window.history.replaceState(null, "", "/sign-up?consent=maybe");

    adoptCookieChoiceFromUrl();

    expect(cookieChoice()).toBeNull();
  });
});

describe("reportSignUp", () => {
  it("loads the container and pushes sign_up once the visitor accepted cookies", () => {
    saveCookieChoice("granted");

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

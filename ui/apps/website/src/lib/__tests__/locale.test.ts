import { describe, expect, it } from "vitest";
import en from "../../../messages/en.json";
import ptBR from "../../../messages/pt-BR.json";
import {
  alternatesOf,
  localeHref,
  localeOfPath,
  translatedPaths,
  withoutLocale,
} from "../locale";

describe("localeOfPath and withoutLocale", () => {
  it.each([
    ["/help", "en", "/help"],
    ["/", "en", "/"],
    ["/pt-br/help", "pt-BR", "/help"],
    ["/pt-br", "pt-BR", "/"],
    ["/pt-brazil", "en", "/pt-brazil"],
  ])("reads %s as %s at %s", (path, locale, english) => {
    expect(localeOfPath(path)).toBe(locale);
    expect(withoutLocale(path)).toBe(english);
  });
});

describe("localeHref", () => {
  it.each([
    ["/help", "pt-BR", "/pt-br/help"],
    [
      "/legal/privacy-policy#cookie-settings",
      "pt-BR",
      "/pt-br/legal/privacy-policy#cookie-settings",
    ],
    ["/nowhere", "pt-BR", "/nowhere"],
    [
      "/demo?from=help&intent=sales",
      "pt-BR",
      "/pt-br/demo?from=help&intent=sales",
    ],
    ["https://docs.shellhub.io", "pt-BR", "https://docs.shellhub.io"],
    ["/help", "en", "/help"],
  ] as const)("links %s from a %s page to %s", (href, locale, expected) => {
    expect(localeHref(href, locale)).toBe(expected);
  });
});

describe("alternatesOf", () => {
  it("names both languages for a translated page, English first", () => {
    expect(alternatesOf("/help")).toEqual([
      { locale: "en", lang: "en", name: "English", href: "/help" },
      {
        locale: "pt-BR",
        lang: "pt-BR",
        name: "Português",
        href: "/pt-br/help",
      },
    ]);
  });

  it("names only English for a page that is not translated", () => {
    expect(alternatesOf("/nowhere").map((a) => a.locale)).toEqual(["en"]);
  });
});

const sharedPrefixes = [
  "nav_",
  "footer_",
  "link_",
  "action_",
  "cta_",
  "faq_",
  "not_found_",
  "status_",
  "github_",
];
const pagePrefixes: Record<string, string> = {
  "/": "landing_",
  "/help": "help_",
  "/getting-started": "getting_started_",
  "/enterprise": "enterprise_",
  "/demo": "demo_",
  "/demo/watch": "watch_",
  "/pricing": "pricing_",
  "/product": "product_",
  "/use-cases": "use_cases_",
};

describe("pt-BR messages", () => {
  const english = Object.keys(en).filter((key) => key !== "$schema");
  const portuguese = new Set(Object.keys(ptBR));

  it("has no key that English does not have", () => {
    expect(
      [...portuguese].filter((key) => key !== "$schema" && !(key in en)),
    ).toEqual([]);
  });

  it("translates the header, the footer and every page it has", () => {
    const pages = translatedPaths["pt-BR"].filter(
      (path) => path in pagePrefixes,
    );
    const required = english.filter(
      (key) =>
        sharedPrefixes.some((prefix) => key.startsWith(prefix)) ||
        pages.some((path) => key.startsWith(pagePrefixes[path])) ||
        pages.some((path) => key.startsWith(`route_${pagePrefixes[path]}`)),
    );
    expect(required.filter((key) => !portuguese.has(key))).toEqual([]);
  });
});

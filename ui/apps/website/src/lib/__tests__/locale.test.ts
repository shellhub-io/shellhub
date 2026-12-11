import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import {
  alternatesOf,
  localeHref,
  localeOfPath,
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

const messageKeys = (locale: string): string[] =>
  Object.keys(
    JSON.parse(
      readFileSync(
        resolve(process.cwd(), "messages", `${locale}.json`),
        "utf8",
      ),
    ) as object,
  );

describe("pt-BR messages", () => {
  const english = messageKeys("en");
  const portuguese = messageKeys("pt-BR");

  it("translates every English message, so no page falls back to English", () => {
    expect(english.filter((key) => !portuguese.includes(key))).toEqual([]);
  });

  it("has no message that English does not have", () => {
    expect(portuguese.filter((key) => !english.includes(key))).toEqual([]);
  });
});

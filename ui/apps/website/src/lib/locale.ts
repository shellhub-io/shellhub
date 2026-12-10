import { baseLocale, locales, type Locale } from "@/paraglide/runtime";

export { baseLocale, locales, type Locale };

interface LocaleFacts {
  prefix: string;
  lang: string;
  name: string;
}

/**
 * localeFacts holds, for each language of the site, the path prefix its pages live under (empty
 * for English, at the root), the BCP 47 tag for the document's lang and for hreflang, and the
 * language's own name, written in that language so a reader who cannot read the page still
 * finds theirs.
 */
export const localeFacts: Record<Locale, LocaleFacts> = {
  en: { prefix: "", lang: "en", name: "English" },
  "pt-BR": { prefix: "/pt-br", lang: "pt-BR", name: "Português" },
};

/**
 * translatedPaths lists, for each language other than English, the paths that have a page in it.
 * A path missing here exists only in English, so a link to it from a translated page goes to the
 * English page, and its English page offers no other language.
 */
export const translatedPaths: Record<
  Exclude<Locale, typeof baseLocale>,
  readonly string[]
> = {
  "pt-BR": [
    "/",
    "/getting-started",
    "/enterprise",
    "/about",
    "/demo",
    "/demo/watch",
    "/help",
    "/pricing",
    "/product",
    "/use-cases",
    "/legal",
    "/legal/terms",
    "/legal/privacy-policy",
    "/legal/dpa",
  ],
};

/**
 * Whether path has a page in locale. Every path has one in English.
 */
export function hasPage(path: string, locale: Locale): boolean {
  return locale === baseLocale || translatedPaths[locale].includes(path);
}

/**
 * The language a site path is in, read from its prefix. A path with no prefix is English.
 */
export function localeOfPath(pathname: string): Locale {
  return (
    locales.find((locale) => {
      const { prefix } = localeFacts[locale];
      return (
        prefix !== "" &&
        (pathname === prefix || pathname.startsWith(`${prefix}/`))
      );
    }) ?? baseLocale
  );
}

/**
 * A site path with its language prefix taken off: /pt-br/help is /help, and /pt-br is /.
 */
export function withoutLocale(pathname: string): string {
  const { prefix } = localeFacts[localeOfPath(pathname)];
  return pathname.slice(prefix.length) || "/";
}

/**
 * localeHref turns an href written for the English site into the one a page in locale links to.
 * A path that has a page in locale gets the locale's prefix, with its query and fragment kept;
 * an address off the site, an anchor and a path with no page in locale come back unchanged, so
 * the link still opens a page that exists.
 */
export function localeHref(href: string, locale: Locale): string {
  if (!href.startsWith("/")) return href;
  const cut = href.search(/[?#]/);
  const path = cut === -1 ? href : href.slice(0, cut);
  const rest = cut === -1 ? "" : href.slice(cut);
  if (!hasPage(path, locale)) return href;
  const { prefix } = localeFacts[locale];
  return `${prefix}${path === "/" && prefix ? "" : path}${rest}`;
}

/**
 * alternatesOf lists the pages that are path in every language it exists in, each with its
 * lang tag and href, English first. A path that exists only in English has one entry.
 */
export function alternatesOf(
  path: string,
): { locale: Locale; lang: string; name: string; href: string }[] {
  return locales
    .filter((locale) => hasPage(path, locale))
    .map((locale) => ({
      locale,
      lang: localeFacts[locale].lang,
      name: localeFacts[locale].name,
      href: localeHref(path, locale),
    }));
}

/**
 * The localStorage key that holds the language a visitor picked in the language switch. The
 * script in the page head reads it before the browser's own languages.
 */
export const localeStorageKey = "shellhub-locale";

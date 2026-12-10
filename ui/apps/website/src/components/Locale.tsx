import { createContext, useContext, type ReactNode } from "react";
import { baseLocale, type Locale } from "@/lib/locale";

const CurrentLocale = createContext<Locale>(baseLocale);

/**
 * LocaleProvider provides the language of the page being rendered. Every page is built ahead of
 * time, one HTML file per path and language, so the language is known when the page renders and
 * passes down as a value, never read from the browser.
 */
export function LocaleProvider({
  value,
  children,
}: {
  value: Locale;
  children: ReactNode;
}) {
  return (
    <CurrentLocale.Provider value={value}>{children}</CurrentLocale.Provider>
  );
}

/**
 * useLocale returns the language of the page being rendered, English when no provider is above.
 */
// eslint-disable-next-line react-refresh/only-export-components -- the hook reads the context this file owns, so it lives beside its provider
export function useLocale(): Locale {
  return useContext(CurrentLocale);
}

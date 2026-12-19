import type { ReactNode } from "react";
import type { Locale } from "@/lib/locale";
import { CurrentLocale } from "@/components/useLocale";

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

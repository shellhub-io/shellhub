import { createContext, useContext } from "react";
import { baseLocale, type Locale } from "@/lib/locale";

/**
 * CurrentLocale holds the language of the page being rendered. LocaleProvider sets it.
 */
export const CurrentLocale = createContext<Locale>(baseLocale);

/**
 * useLocale returns the language of the page being rendered, English when no provider is above.
 */
export function useLocale(): Locale {
  return useContext(CurrentLocale);
}

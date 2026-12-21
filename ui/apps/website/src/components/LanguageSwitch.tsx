import { cn } from "@shellhub/design-system/cn";
import type { ReactNode } from "react";
import { useCurrentPath } from "@/components/useCurrentPath";
import { useLocale } from "@/components/useLocale";
import { useLocationSearch } from "@/lib/hydration";
import { alternatesOf, localeLinkProps, type Locale } from "@/lib/locale";
import { m } from "@/paraglide/messages";

const FLAG: Record<Locale, ReactNode> = {
  en: (
    <svg
      viewBox="0 0 30 20"
      aria-hidden="true"
      className="h-3 w-[18px] shrink-0 rounded-[2px]"
    >
      <rect width="30" height="20" fill="#b22234" />
      {[1, 3, 5, 7, 9, 11].map((i) => (
        <rect
          key={i}
          y={(i * 20) / 13}
          width="30"
          height={20 / 13}
          fill="#fff"
        />
      ))}
      <rect width="12" height={(7 * 20) / 13} fill="#3c3b6e" />
    </svg>
  ),
  "pt-BR": (
    <svg
      viewBox="0 0 30 20"
      aria-hidden="true"
      className="h-3 w-[18px] shrink-0 rounded-[2px]"
    >
      <rect width="30" height="20" fill="#009b3a" />
      <path d="M15 2.5 27 10 15 17.5 3 10z" fill="#fedf00" />
      <circle cx="15" cy="10" r="4.4" fill="#002776" />
    </svg>
  ),
};

/**
 * LanguageSwitch links the page being rendered in each other language it has a page in, each
 * named in its own language beside its flag. The flag is a mark, never the only sign, since a
 * flag names a country and a language has readers in many. A click remembers the choice, so
 * LanguageSuggestion stops offering this visitor the language their browser prefers, and carries
 * the page's query and fragment. A page that exists in one language, and the 404 page, render
 * nothing.
 */
export function LanguageSwitch({ className }: { className?: string }) {
  const path = useCurrentPath();
  const locale = useLocale();
  const search = useLocationSearch();
  const others = alternatesOf(path).filter((a) => a.locale !== locale);
  if (path === "/404" || others.length === 0) return null;

  return (
    <div
      // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- this groups related content, not form controls, so a <fieldset> does not fit
      role="group"
      aria-label={m.nav_language({}, { locale })}
      className={cn("flex items-center gap-1", className)}
    >
      {others.map((other) => (
        <a
          key={other.locale}
          {...localeLinkProps(other, search)}
          lang={other.lang}
          className="inline-flex items-center gap-2 rounded-lg px-2 py-1.5 text-[13px] font-medium text-text-secondary transition-colors hover:text-text-primary"
        >
          {FLAG[other.locale]}
          {other.name}
        </a>
      ))}
    </div>
  );
}

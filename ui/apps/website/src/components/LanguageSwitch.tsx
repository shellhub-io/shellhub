import type { ReactNode } from "react";
import { cn } from "@shellhub/design-system/cn";
import { useCurrentPath } from "@/components/CurrentPath";
import { useLocale } from "@/components/Locale";
import { alternatesOf, localeStorageKey, type Locale } from "@/lib/locale";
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

function remember(locale: Locale) {
  try {
    localStorage.setItem(localeStorageKey, locale);
  } catch {
    return;
  }
}

/**
 * LanguageSwitch links the page being rendered in each other language it has a page in, each
 * named in its own language beside its flag. The flag is a mark, never the only sign, since a
 * flag names a country and a language has readers in many. A click remembers the choice, so the
 * script in the page head stops sending this visitor to the language their browser prefers. A
 * page that exists in one language renders nothing.
 */
export function LanguageSwitch({ className }: { className?: string }) {
  const path = useCurrentPath();
  const locale = useLocale();
  const others = alternatesOf(path).filter((a) => a.locale !== locale);
  if (others.length === 0) return null;

  return (
    <div
      role="group"
      aria-label={m.nav_language({}, { locale })}
      className={cn("flex items-center gap-1", className)}
    >
      {others.map((other) => (
        <a
          key={other.locale}
          href={other.href}
          hrefLang={other.lang}
          lang={other.lang}
          onClick={() => remember(other.locale)}
          className="inline-flex items-center gap-2 rounded-lg px-2 py-1.5 text-[13px] font-medium text-text-secondary transition-colors hover:text-text-primary"
        >
          {FLAG[other.locale]}
          {other.name}
        </a>
      ))}
    </div>
  );
}

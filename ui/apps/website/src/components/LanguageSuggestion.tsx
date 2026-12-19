import { XMarkIcon } from "@heroicons/react/24/outline";
import { useState } from "react";
import { useCurrentPath } from "@/components/useCurrentPath";
import { useLocale } from "@/components/useLocale";
import { useHydrated, useLocationSearch } from "@/lib/hydration";
import {
  alternatesOf,
  localeLinkProps,
  rememberLocale,
  storedLocale,
} from "@/lib/locale";
import { m } from "@/paraglide/messages";

function prefersPortuguese(): boolean {
  const langs = navigator.languages?.length
    ? navigator.languages
    : [navigator.language ?? ""];
  for (const lang of langs) {
    const tag = lang.toLowerCase();
    if (tag === "en" || tag.startsWith("en-")) return false;
    if (tag === "pt" || tag.startsWith("pt-")) return true;
  }
  return false;
}

/**
 * LanguageSuggestion offers the Portuguese page to a visitor on an English page whose browser
 * prefers Portuguese and who has not picked a language. It reads the browser only after
 * hydration, so the built page and crawlers never show it. Following the link stores the choice
 * and keeps the page's query and fragment; closing it stores English. Either way it does not come
 * back.
 */
export function LanguageSuggestion() {
  const path = useCurrentPath();
  const locale = useLocale();
  const twin = alternatesOf(path).find((a) => a.locale === "pt-BR");
  const hydrated = useHydrated();
  const search = useLocationSearch();
  const [closed, setClosed] = useState(false);

  if (
    !hydrated ||
    closed ||
    locale !== "en" ||
    !twin ||
    storedLocale() !== null ||
    !prefersPortuguese()
  )
    return null;

  return (
    <div
      lang="pt-BR"
      className="fixed inset-x-0 top-14 z-appbar border-b border-primary/30 bg-primary/[0.12] backdrop-blur-xl [[data-menu-open]_&]:hidden"
    >
      <div className="mx-auto flex max-w-7xl items-center gap-3 px-4 py-2 text-[13px] sm:px-8">
        <span className="min-w-0 flex-1 text-text-secondary">
          {m.language_suggestion({}, { locale: "pt-BR" })}{" "}
          <a
            {...localeLinkProps(twin, search)}
            className="font-medium text-primary hover:underline"
          >
            {m.language_suggestion_link({}, { locale: "pt-BR" })}
          </a>
        </span>
        <button
          type="button"
          aria-label={m.demo_close({}, { locale: "pt-BR" })}
          onClick={() => {
            rememberLocale("en");
            setClosed(true);
          }}
          className="rounded-md p-1 text-text-muted hover:bg-hover-subtle hover:text-text-primary"
        >
          <XMarkIcon aria-hidden="true" className="size-4" />
        </button>
      </div>
    </div>
  );
}

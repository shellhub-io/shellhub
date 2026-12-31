import { ArrowRightIcon } from "@heroicons/react/24/outline";
import { Section } from "@/components";
import { NavAnchor } from "@/components/NavAnchor";
import { SectionIntro } from "@/components/SectionIntro";
import { useLocale } from "@/components/useLocale";
import { m } from "@/paraglide/messages";
import { casesIn } from "@/views/solutions/cases";

/**
 * Landing section listing the use cases, each a row that opens its block on the use cases
 * page, then a link to the whole page.
 */
export function UseCases() {
  const locale = useLocale();
  return (
    <Section>
      <SectionIntro
        eyebrow={m.landing_cases_eyebrow({}, { locale })}
        title={m.landing_cases_title({}, { locale })}
        lead={m.landing_cases_lead({}, { locale })}
      />

      <ul className="mt-10 rounded-2xl bg-surface px-5 py-2 shadow-sheet sm:px-8">
        {casesIn(locale).map((c) => (
          <li key={c.slug} className="border-t border-border first:border-t-0">
            <NavAnchor
              href={`/use-cases#${c.slug}`}
              className="group grid gap-1 py-5 sm:grid-cols-[minmax(0,1fr)_minmax(0,1.3fr)_auto] sm:items-center sm:gap-8"
            >
              <span className="text-[17px] font-semibold tracking-[-0.01em] text-text-primary">
                {c.name}
              </span>
              <span className="text-[15px] text-text-secondary">{c.menu}</span>
              <ArrowRightIcon
                className="hidden size-4 text-text-muted transition-transform group-hover:translate-x-0.5 group-hover:text-primary sm:block"
                strokeWidth={2}
                aria-hidden="true"
              />
            </NavAnchor>
          </li>
        ))}
      </ul>

      <NavAnchor
        href="/use-cases"
        className="group mt-8 inline-flex items-center gap-1.5 text-sm text-primary"
      >
        {m.landing_cases_link({}, { locale })}
        <ArrowRightIcon
          className="size-3.5 transition-transform group-hover:translate-x-0.5"
          strokeWidth={2}
          aria-hidden="true"
        />
      </NavAnchor>
    </Section>
  );
}

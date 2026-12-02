import { ArrowRightIcon } from "@heroicons/react/24/outline";
import { Section } from "@/components";
import { SectionIntro } from "@/components/SectionIntro";
import { cases } from "@/views/solutions/cases";

/**
 * Landing section listing the use cases, each a row that opens its block on the use cases
 * page, then a link to the whole page.
 */
export function UseCases() {
  return (
    <Section>
      <SectionIntro
        eyebrow="Use cases"
        title="What teams use ShellHub for."
        lead="The same agent and the same gateway, put to work on different problems."
      />

      <ul className="mt-12 border-b border-border">
        {cases.map((c) => (
          <li key={c.slug} className="border-t border-border">
            <a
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
            </a>
          </li>
        ))}
      </ul>

      <a
        href="/use-cases"
        className="group mt-8 inline-flex items-center gap-1.5 text-sm text-primary"
      >
        See all use cases
        <ArrowRightIcon
          className="size-3.5 transition-transform group-hover:translate-x-0.5"
          strokeWidth={2}
          aria-hidden="true"
        />
      </a>
    </Section>
  );
}

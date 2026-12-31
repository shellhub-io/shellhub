import { PlusIcon, MinusIcon } from "@heroicons/react/24/outline";
import { Reveal } from "@shellhub/design-system/components";
import { useLocale } from "@/components/useLocale";
import { m } from "@/paraglide/messages";
import { Section } from "./Section";
import { SectionHeader } from "./SectionHeader";

function FAQItem({ q, a, index }: { q: string; a: string; index: number }) {
  return (
    <Reveal delay={index * 0.04}>
      <details className="group border-b border-border">
        <summary className="flex cursor-pointer list-none items-center justify-between gap-4 py-5 marker:hidden [&::-webkit-details-marker]:hidden">
          <h4 className="text-sm font-semibold transition-colors group-hover:text-primary">
            {q}
          </h4>
          <PlusIcon
            className="h-4 w-4 shrink-0 text-text-muted group-open:hidden"
            aria-hidden="true"
          />
          <MinusIcon
            className="hidden h-4 w-4 shrink-0 text-text-muted group-open:block"
            aria-hidden="true"
          />
        </summary>
        <p className="pb-5 pr-8 text-sm leading-relaxed text-text-secondary">
          {a}
        </p>
      </details>
    </Reveal>
  );
}

/**
 * A centered list of questions, each one opening its answer in place with the browser's own
 * disclosure, so the answers are in the page without JavaScript. The pricing and use-cases pages
 * use it, so a question reads the same wherever it is asked.
 */
export function FAQ({
  items,
  bordered = false,
}: {
  items: { q: string; a: string }[];
  bordered?: boolean;
}) {
  const locale = useLocale();
  return (
    <Section bordered={bordered} containerClassName="max-w-3xl">
      <SectionHeader title={m.faq_title({}, { locale })} />

      <div className="site-sheet px-5 py-2 sm:px-8">
        {items.map((faq, i) => (
          <FAQItem key={faq.q} q={faq.q} a={faq.a} index={i} />
        ))}
      </div>
    </Section>
  );
}

import { Reveal } from "@shellhub/design-system/components";
import { Section } from "@/components";
import { useLocale } from "@/components/useLocale";
import type { ContactAction } from "@/links";
import { m } from "@/paraglide/messages";
import { LandingActions } from "./LandingActions";

/**
 * Closing call to action of the landing page and the enterprise page. It ends on LandingActions,
 * the same pair the landing hero opens with; contact replaces its second action, for a page that
 * reaches the team another way.
 */
export function CTA({ contact }: { contact?: ContactAction }) {
  const locale = useLocale();
  return (
    <Section background="surface" className="text-center">
      <Reveal>
        <h2 className="text-[clamp(1.75rem,4vw,3rem)] font-bold tracking-[-0.03em] leading-tight mb-4">
          {m.cta_title({}, { locale })}
        </h2>
      </Reveal>
      <Reveal>
        <p className="text-sm text-text-secondary max-w-md mx-auto mb-10 leading-relaxed">
          {m.cta_lead({}, { locale })}
        </p>
      </Reveal>
      <Reveal>
        <LandingActions contact={contact} />
      </Reveal>
    </Section>
  );
}

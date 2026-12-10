import { Button } from "@shellhub/design-system/primitives";
import { GlowOrbs } from "@shellhub/design-system/components";
import { FeatureListItem, HighlightCard, Section } from "@/components";
import { signupUrl } from "@/links";
import { useLocale } from "@/components/Locale";
import { m } from "@/paraglide/messages";
import { CloudCalculator } from "./CloudCalculator";
import { CommunityCard } from "./CommunityCard";
import { EnterpriseCard } from "./EnterpriseCard";

const cloud = [
  m.pricing_cloud_f1,
  m.pricing_cloud_f2,
  m.pricing_cloud_f3,
  m.pricing_cloud_f4,
  m.pricing_cloud_f5,
  m.pricing_cloud_f6,
];

/**
 * Cloud and Enterprise side by side with equal weight, their rows kept level by a subgrid, and
 * the open-source edition in one quieter card under them.
 */
export function TierCards() {
  const locale = useLocale();
  return (
    <Section bordered={false} padding="md">
      <div className="grid grid-cols-1 gap-6 md:grid-cols-2 md:grid-rows-[repeat(5,auto)]">
        <HighlightCard
          color="primary"
          className="flex flex-col p-8 md:row-span-5 md:grid md:grid-rows-subgrid md:gap-y-0"
        >
          <GlowOrbs preset="corner" tone="primary" />
          <div className="relative mb-6 flex min-h-8 items-center gap-3">
            <h3 className="text-lg font-bold">Cloud</h3>
          </div>
          <div className="relative">
            <CloudCalculator />
            <p className="mt-5 text-sm leading-relaxed text-text-secondary">
              {m.pricing_cloud_body({}, { locale })}
            </p>
          </div>
          <p className="relative mt-8 border-t border-white/10 pt-8 text-sm text-text-secondary">
            {m.pricing_cloud_plus({}, { locale })}
          </p>
          <ul className="relative mb-8 mt-3 space-y-2.5">
            {cloud.map((f) => (
              <FeatureListItem key={f({}, { locale: "en" })} color="green">
                {f({}, { locale })}
              </FeatureListItem>
            ))}
          </ul>
          <div className="relative">
            <Button
              as="a"
              href={signupUrl}
              variant="primary"
              size="lg"
              glow
              fullWidth
            >
              {m.pricing_cloud_cta({}, { locale })}
            </Button>
          </div>
        </HighlightCard>
        <EnterpriseCard />
      </div>

      <CommunityCard />
    </Section>
  );
}

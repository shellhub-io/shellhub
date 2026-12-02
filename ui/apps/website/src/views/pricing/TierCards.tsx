import { Button } from "@shellhub/design-system/primitives";
import { GlowOrbs } from "@shellhub/design-system/components";
import { FeatureListItem, HighlightCard, Section } from "@/components";
import { signupUrl } from "@/links";
import { CloudCalculator } from "./CloudCalculator";
import { CommunityCard } from "./CommunityCard";
import { EnterpriseCard } from "./EnterpriseCard";

const cloud = [
  "Nothing to install on the server side",
  "Multi-factor authentication",
  "Session recording and playback",
  "Web endpoints",
  "One namespace per subscription",
  "Best-effort support by ticket and email",
];

/**
 * Cloud and Enterprise side by side with equal weight, their rows kept level by a subgrid, and
 * the open-source edition in one quieter card under them.
 */
export function TierCards() {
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
            <span className="rounded-full border border-primary/40 bg-primary/15 px-2 py-0.5 font-mono text-2xs font-semibold uppercase tracking-[0.1em] text-primary-light">
              Most popular
            </span>
          </div>
          <div className="relative">
            <CloudCalculator />
            <p className="mt-5 text-sm leading-relaxed text-text-secondary">
              Fully managed by us. One service for every customer, with each
              namespace isolated from the others.
            </p>
          </div>
          <p className="relative mt-8 border-t border-white/10 pt-8 text-sm text-text-secondary">
            Everything in Community, plus
          </p>
          <ul className="relative mb-8 mt-3 space-y-2.5">
            {cloud.map((f) => (
              <FeatureListItem key={f} color="green">
                {f}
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
              Create account
            </Button>
          </div>
        </HighlightCard>
        <EnterpriseCard />
      </div>

      <CommunityCard />
    </Section>
  );
}

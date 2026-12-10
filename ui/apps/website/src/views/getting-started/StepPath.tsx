import {
  ArrowRightIcon,
  BuildingOffice2Icon,
  ServerIcon,
} from "@heroicons/react/24/outline";
import {
  GlowOrbs,
  Reveal,
  ShimmerCard,
} from "@shellhub/design-system/components";
import {
  Badge,
  Button,
  Card,
  IconBadge,
  ShellHubCloudIcon,
} from "@shellhub/design-system/primitives";
import { FeatureListItem, HighlightCard } from "@/components";
import { signupUrl, talkToSales } from "@/links";
import { localeHref } from "@/lib/locale";
import { useLocale } from "@/components/Locale";
import { m } from "@/paraglide/messages";

interface StepPathProps {
  onSelectSelfHosted: () => void;
}

/**
 * First step of getting started: choose the hosted service or self-hosting. Only the self-hosted
 * card continues in-page — onSelectSelfHosted advances to the setup step, while the hosted card
 * leaves for the console.
 */
export function StepPath({ onSelectSelfHosted }: StepPathProps) {
  const locale = useLocale();
  const sales = talkToSales("getting-started", locale);
  return (
    <div className="flex flex-col gap-6 max-w-3xl mx-auto w-full">
      <div className="grid md:grid-cols-2 gap-6">
        <Reveal delay={0}>
          <ShimmerCard className="h-full">
            <HighlightCard color="primary" className="p-8 flex flex-col h-full">
              <GlowOrbs preset="corner" tone="primary" />
              <div className="relative flex items-center gap-3 mb-4">
                <IconBadge
                  color="primary"
                  className="shadow-[0_0_12px_theme(colors.primary.DEFAULT/15%)]"
                >
                  <ShellHubCloudIcon className="h-5" />
                </IconBadge>
                <Badge shape="pill" color="green">
                  {m.getting_started_recommended({}, { locale })}
                </Badge>
              </div>

              <h3 className="text-lg font-bold mb-2">ShellHub Cloud</h3>
              <p className="text-sm text-text-secondary leading-relaxed mb-6">
                {m.getting_started_cloud_body({}, { locale })}
              </p>

              <ul className="space-y-2.5 mb-8 flex-1">
                {[
                  m.getting_started_cloud_f1({}, { locale }),
                  m.getting_started_cloud_f2({}, { locale }),
                  m.getting_started_cloud_f3({}, { locale }),
                ].map((item) => (
                  <FeatureListItem key={item} color="green">
                    {item}
                  </FeatureListItem>
                ))}
              </ul>

              <Button
                as="a"
                href={signupUrl}
                variant="primary"
                size="lg"
                glow
                fullWidth
              >
                {m.action_start_free({}, { locale })}
              </Button>
            </HighlightCard>
          </ShimmerCard>
        </Reveal>

        <Reveal delay={0.1}>
          <ShimmerCard className="h-full">
            <div className="bg-card/60 border border-border rounded-xl p-8 flex flex-col h-full hover:border-border-light transition-colors duration-300">
              <div className="flex items-center gap-3 mb-4">
                <div className="w-10 h-10 rounded-lg bg-white/[0.04] border border-border flex items-center justify-center">
                  <ServerIcon className="w-5 h-5 text-text-secondary" />
                </div>
                <span className="px-2 py-0.5 text-2xs font-mono font-semibold uppercase tracking-[0.1em] bg-white/[0.03] text-text-muted border border-border rounded-full">
                  {m.getting_started_open_source({}, { locale })}
                </span>
              </div>

              <h3 className="text-lg font-bold mb-2">
                {m.getting_started_self_title({}, { locale })}
              </h3>
              <p className="text-sm text-text-secondary leading-relaxed mb-6">
                {m.getting_started_self_body({}, { locale })}
              </p>

              <ul className="space-y-2.5 mb-8 flex-1">
                {[
                  m.getting_started_open_source({}, { locale }),
                  m.getting_started_self_f2({}, { locale }),
                  m.getting_started_self_f3({}, { locale }),
                ].map((item) => (
                  <FeatureListItem key={item} color="muted">
                    {item}
                  </FeatureListItem>
                ))}
              </ul>

              <Button
                variant="surface"
                size="lg"
                fullWidth
                className="hover:scale-[1.02] active:scale-[0.98]"
                onClick={onSelectSelfHosted}
              >
                {m.getting_started_continue({}, { locale })}
              </Button>
            </div>
          </ShimmerCard>
        </Reveal>
      </div>

      <Reveal delay={0.2}>
        <Card className="p-6 flex flex-col sm:flex-row items-start sm:items-center gap-5 hover:border-primary/30 transition-colors duration-300">
          <IconBadge color="primary">
            <BuildingOffice2Icon className="w-5 h-5 text-primary" />
          </IconBadge>
          <div className="flex-1 min-w-0">
            <h3 className="text-sm font-bold mb-1">Enterprise</h3>
            <p className="text-xs text-text-secondary leading-relaxed">
              {m.getting_started_enterprise_body({}, { locale })}
            </p>
          </div>
          <Button
            as="a"
            href={localeHref(sales.to, locale)}
            variant="outline"
            size="sm"
            className="px-4 py-2 text-xs gap-1.5 shrink-0"
            iconRight={
              <ArrowRightIcon
                className="w-3.5 h-3.5"
                strokeWidth={2.5}
                aria-hidden="true"
              />
            }
          >
            {sales.label}
          </Button>
        </Card>
      </Reveal>
    </div>
  );
}

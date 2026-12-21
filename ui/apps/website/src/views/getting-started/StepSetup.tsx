import { ArrowLeftIcon, ArrowRightIcon } from "@heroicons/react/24/outline";
import { Reveal } from "@shellhub/design-system/components";
import { Button } from "@shellhub/design-system/primitives";
import { useLocale } from "@/components/useLocale";
import { selfHostCommunity } from "@/links";
import { m } from "@/paraglide/messages";

const STEPS = [
  m.getting_started_setup_1,
  m.getting_started_setup_2,
  m.getting_started_setup_3,
  m.getting_started_setup_4,
];

interface StepSetupProps {
  onBack: () => void;
}

/**
 * Second step of getting started: the four steps of self-hosting, and the docs' quickstart that
 * walks through them with the commands for the current release.
 * onBack returns to the choice rather than using browser history, which would leave the page.
 */
export function StepSetup({ onBack }: StepSetupProps) {
  const locale = useLocale();
  return (
    <div className="max-w-xl mx-auto w-full">
      <Reveal>
        <ol className="mb-8 space-y-3">
          {STEPS.map((step, i) => (
            <li
              key={step({}, { locale: "en" })}
              className="flex gap-3 text-sm leading-relaxed text-text-secondary"
            >
              <span className="w-5 shrink-0 font-mono text-xs text-primary">
                {i + 1}
              </span>
              {step({}, { locale })}
            </li>
          ))}
        </ol>
      </Reveal>

      <Reveal delay={0.15}>
        <div className="flex items-center justify-between">
          <Button
            variant="secondary"
            className="group"
            onClick={onBack}
            icon={
              <ArrowLeftIcon
                className="w-4 h-4 group-hover:-translate-x-0.5 transition-transform duration-300"
                aria-hidden="true"
              />
            }
          >
            {m.getting_started_back({}, { locale })}
          </Button>

          <a
            href={selfHostCommunity.href}
            className="inline-flex items-center gap-1.5 text-sm font-medium text-primary hover:gap-2.5 transition-all group"
          >
            {m.getting_started_quickstart({}, { locale })}
            <ArrowRightIcon
              className="w-3 h-3 group-hover:translate-x-0.5 transition-transform"
              aria-hidden="true"
            />
          </a>
        </div>
      </Reveal>
    </div>
  );
}

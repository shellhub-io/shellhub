import { ArrowLeftIcon, ArrowRightIcon } from "@heroicons/react/24/outline";
import { Reveal } from "@shellhub/design-system/components";
import { Button } from "@shellhub/design-system/primitives";
import { selfHostCommunity } from "@/links";

const STEPS = [
  "Clone a release of the repository and generate the keys with make keygen.",
  "Set your domain and a database password in .env.override.",
  "Run make start, open the server's address and create the first account.",
  "Install the agent on each device you want to reach.",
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
  return (
    <div className="max-w-xl mx-auto w-full">
      <Reveal>
        <ol className="mb-8 space-y-3">
          {STEPS.map((step, i) => (
            <li
              key={step}
              className="flex gap-3 text-sm leading-relaxed text-text-secondary"
            >
              <span className="w-5 shrink-0 font-mono text-xs text-primary">
                {i + 1}
              </span>
              {step}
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
            Back
          </Button>

          <a
            href={selfHostCommunity.href}
            className="inline-flex items-center gap-1.5 text-sm font-medium text-primary hover:gap-2.5 transition-all group"
          >
            Follow the self-hosting quickstart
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

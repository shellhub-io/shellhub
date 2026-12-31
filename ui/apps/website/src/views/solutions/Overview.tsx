import { ArrowRightIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import type { ReactNode } from "react";
import IconRobot from "~icons/ph/robot-duotone";
import { SiteLayout } from "@/components";
import { FAQ } from "@/components/FAQ";
import { NavAnchor } from "@/components/NavAnchor";
import { TextLink } from "@/components/TextLink";
import { useLocale } from "@/components/useLocale";
import { requestDemo, selfHostCommunity, startOnCloud } from "@/links";
import { m } from "@/paraglide/messages";
import { CaseBar } from "./CaseBar";
import { Closing, PageHero, PlatformStrip } from "./CasePage";
import {
  casesIn,
  fleetConnectionIn,
  remoteAccessIn,
  useCasesFaqIn,
  type Case,
  type Point,
} from "./cases";
import { HeroTiles } from "./HeroTiles";
import { HeroArt, VisualView } from "./visuals";

function firstSentence(text: string): string {
  const end = text.search(/\.(\s|$)/);
  return end === -1 ? text : text.slice(0, end + 1);
}

function Points({ points }: { points: (Point & { href?: string })[] }) {
  return (
    <ul className="mt-8 grid border-t border-border">
      {points.map((p) => (
        <li key={p.title} className="border-b border-border py-5">
          <h3 className="flex items-center gap-2 text-[15.5px] font-semibold">
            <p.icon
              aria-hidden="true"
              className="size-4 shrink-0 text-primary"
            />
            {p.href ? (
              <a
                href={p.href}
                className="group inline-flex items-center gap-1.5 hover:text-primary"
              >
                {p.title}
                <ArrowRightIcon
                  aria-hidden="true"
                  strokeWidth={2}
                  className="size-3.5 text-primary transition-transform group-hover:translate-x-0.5"
                />
              </a>
            ) : (
              p.title
            )}
          </h3>
          <p className="mt-1.5 text-sm leading-relaxed text-text-secondary">
            {firstSentence(p.body)}
          </p>
        </li>
      ))}
    </ul>
  );
}

function Problem({
  c,
  flip,
  surface,
  points = c.points,
  side = c.hero.art && <HeroArt spec={c.hero.art} />,
}: {
  c: Case;
  flip: boolean;
  surface: boolean;
  points?: (Point & { href?: string })[];
  side?: ReactNode;
}) {
  const art = side;
  return (
    <section
      id={c.slug}
      className={cn(
        "mx-auto max-w-7xl scroll-mt-28 px-4 sm:px-8",
        surface ? "py-6" : "py-16 sm:py-20",
      )}
    >
      <div className={cn(surface && "site-sheet px-5 py-12 sm:px-12 sm:py-16")}>
        <div
          className={cn(
            art && "grid gap-12 lg:grid-cols-[minmax(0,1fr)_440px] lg:gap-16",
            art && "items-center",
          )}
        >
          <div className={cn(art && flip && "lg:order-2")}>
            <p
              data-markdown-skip
              className="text-[15px] font-semibold text-primary"
            >
              {c.name}
            </p>
            <h2 className="mt-4 max-w-3xl text-balance text-[clamp(1.9rem,3.4vw,2.8rem)] font-semibold leading-tight tracking-[-0.01em]">
              {c.hero.title}
            </h2>
            <p className="mt-4 max-w-2xl text-pretty text-[17px] leading-relaxed text-text-secondary">
              {c.hero.lead}
            </p>
            <Points points={points} />
          </div>
          {art && (
            <div className={cn("hidden lg:block", flip && "lg:order-1")}>
              {art}
            </div>
          )}
        </div>
      </div>
    </section>
  );
}

/**
 * SolutionsOverview renders every use case on one page: a hero over the device map, how the
 * connection works, then a block per use case with its problem, its lead and the first sentence
 * of each of its points, a link to the product page for the features behind them, the platform
 * strip, the closing and one FAQ that takes the strongest objections from every use case.
 */
export default function SolutionsOverview() {
  const locale = useLocale();
  const cases = casesIn(locale);
  const fleetConnection = fleetConnectionIn(locale);
  const fleet = remoteAccessIn(locale);
  const problems = cases.filter((c) => c.slug !== fleet.slug);
  return (
    <SiteLayout>
      <CaseBar
        page={m.use_cases_crumb({}, { locale })}
        entries={cases.map((c) => ({ slug: c.slug, name: c.name }))}
      />
      <PageHero
        crumb={m.use_cases_crumb({}, { locale })}
        title={m.use_cases_title({}, { locale })}
        lead={m.use_cases_lead({}, { locale })}
      >
        <HeroTiles
          label={m.use_cases_tiles_label({}, { locale })}
          tiles={cases}
        />
        {fleet.hero.visual && (
          <div className="mt-12">
            <VisualView visual={fleet.hero.visual} />
          </div>
        )}
      </PageHero>

      <section className="mx-auto max-w-7xl px-4 py-6 sm:px-8">
        <div className="site-sheet px-5 py-12 sm:px-12 sm:py-16">
          <h2 className="max-w-3xl text-balance text-[clamp(1.9rem,3.4vw,2.8rem)] font-semibold leading-tight tracking-[-0.01em]">
            {fleetConnection.title}
          </h2>
          <p className="mt-4 max-w-2xl text-pretty text-[17px] leading-relaxed text-text-secondary">
            {fleetConnection.lead}
          </p>
          <div className="mt-12">
            <VisualView visual={fleetConnection.diagram} />
          </div>
        </div>
      </section>

      <Problem
        c={fleet}
        flip={false}
        surface={false}
        points={[
          ...fleet.points,
          {
            icon: IconRobot,
            title: m.use_cases_ai_title({}, { locale }),
            body: m.use_cases_ai_body({}, { locale }),
            href: "#ai-agents",
          },
        ]}
      />
      {problems.map((c, i) => (
        <Problem key={c.slug} c={c} flip={i % 2 === 0} surface={i % 2 === 0} />
      ))}

      <section className="mx-auto max-w-7xl px-4 py-6 sm:px-8">
        <div className="site-sheet flex flex-wrap items-center justify-between gap-4 px-5 py-8 sm:px-12">
          <p className="text-[clamp(1.25rem,2vw,1.5rem)] font-semibold tracking-[-0.02em]">
            {m.use_cases_features_line({}, { locale })}
          </p>
          <NavAnchor
            href="/product"
            className="text-[15px] font-medium text-primary hover:underline"
          >
            {m.use_cases_features_link({}, { locale })}
          </NavAnchor>
        </div>
      </section>

      <PlatformStrip />
      <Closing
        title={m.use_cases_closing_title({}, { locale })}
        lead={
          <>
            {m.landing_free_before({}, { locale })}{" "}
            <TextLink href={selfHostCommunity.href}>
              {m.landing_free_link({}, { locale })}
            </TextLink>{" "}
            {m.landing_free_after({}, { locale })}
          </>
        }
        cta={{
          primary: startOnCloud(locale),
          secondary: requestDemo("use-cases", locale),
        }}
      />
      <FAQ items={useCasesFaqIn(locale)} />
    </SiteLayout>
  );
}

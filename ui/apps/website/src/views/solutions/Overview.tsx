import type { ReactNode } from "react";
import { ArrowRightIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import IconRobot from "~icons/ph/robot-duotone";
import { SiteLayout } from "@/components";
import { FAQ } from "@/components/FAQ";
import { TextLink } from "@/components/TextLink";
import { requestDemo, selfHostCommunity, startOnCloud } from "@/links";
import {
  cases,
  fleetConnection,
  remoteAccess,
  useCasesFaq,
  type Case,
  type Point,
} from "./cases";
import { Closing, PageHero, PlatformStrip } from "./CasePage";
import { CaseBar } from "./CaseBar";
import { HeroArt, VisualView } from "./visuals";
import { HeroTiles } from "./HeroTiles";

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
        "scroll-mt-28 border-t border-border",
        surface && "bg-surface",
      )}
    >
      <div className="mx-auto max-w-7xl px-4 py-24 sm:px-8">
        <div
          className={cn(
            art && "grid gap-12 lg:grid-cols-[minmax(0,1fr)_440px] lg:gap-16",
            art && "items-center",
          )}
        >
          <div className={cn(art && flip && "lg:order-2")}>
            <p
              data-markdown-skip
              className="font-mono text-2xs font-semibold uppercase tracking-label text-primary"
            >
              {c.name}
            </p>
            <h2 className="mt-4 max-w-3xl text-balance text-[clamp(1.9rem,3.4vw,2.8rem)] font-bold leading-tight tracking-[-0.03em]">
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
  const fleet = remoteAccess;
  const problems = cases.filter((c) => c.slug !== fleet.slug);
  return (
    <SiteLayout>
      <CaseBar
        page="Use cases"
        entries={cases.map((c) => ({ slug: c.slug, name: c.name }))}
      />
      <PageHero
        crumb="Use cases"
        title="Connect to devices behind networks you do not control."
        lead="ShellHub gives each device an address your team can SSH to, through the connection the device keeps open itself. No port to open, no VPN to install, no drive to the site."
      >
        <HeroTiles label="Use cases on this page" tiles={cases} />
        {fleet.hero.visual && (
          <div className="mt-12">
            <VisualView visual={fleet.hero.visual} />
          </div>
        )}
      </PageHero>

      <section className="border-t border-border bg-surface">
        <div className="mx-auto max-w-7xl px-4 py-24 sm:px-8">
          <h2 className="max-w-3xl text-balance text-[clamp(1.9rem,3.4vw,2.8rem)] font-bold leading-tight tracking-[-0.03em]">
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
            title: "Or hand it to your AI assistant",
            body: "The assistant finds the unit over MCP and opens the same session as an API key, under a policy.",
            href: "#ai-agents",
          },
        ]}
      />
      {problems.map((c, i) => (
        <Problem key={c.slug} c={c} flip={i % 2 === 0} surface={i % 2 === 0} />
      ))}

      <section className="border-t border-border bg-surface">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-4 px-4 py-12 sm:px-8">
          <p className="text-[clamp(1.25rem,2vw,1.5rem)] font-semibold tracking-[-0.02em]">
            Every feature behind these use cases.
          </p>
          <a
            href="/product"
            className="text-[15px] font-medium text-primary hover:underline"
          >
            See the product
          </a>
        </div>
      </section>

      <PlatformStrip />
      <Closing
        title="Every device you shipped, one SSH command away."
        lead={
          <>
            Free to start on Cloud, with three devices. Or run the{" "}
            <TextLink href={selfHostCommunity.href}>
              open-source Community edition
            </TextLink>{" "}
            yourself.
          </>
        }
        cta={{ primary: startOnCloud(), secondary: requestDemo("use-cases") }}
      />
      <FAQ items={useCasesFaq} bordered />
    </SiteLayout>
  );
}

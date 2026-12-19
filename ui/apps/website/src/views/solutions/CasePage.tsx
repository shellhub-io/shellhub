import { cn } from "@shellhub/design-system/cn";
import type { ReactNode } from "react";
import { ActionButton, type CTAAction } from "@/components";
import { Glow, PageGlow } from "@/components/Glow";
import { IconTile } from "@/components/IconTile";
import { PageSection } from "@/components/PageBlocks";
import { useLocale } from "@/components/useLocale";
import { docsUrl, startOnCloud } from "@/links";
import { m } from "@/paraglide/messages";
import { platformIn, type Grid, type Section } from "./cases";
import { CardArt } from "./visuals";

function Buttons({
  cta,
  centered = false,
}: {
  cta?: CTAPair;
  centered?: boolean;
}) {
  const locale = useLocale();
  const quickstart = {
    label: m.action_quickstart({}, { locale }),
    href: `${docsUrl}/get-started`,
    external: true,
  };
  return (
    <div
      className={cn("mt-8 flex flex-wrap gap-3", centered && "justify-center")}
    >
      <ActionButton action={cta?.primary ?? startOnCloud(locale)} />
      <ActionButton
        variant="outline"
        className="border-white/15 text-text-primary"
        action={cta?.secondary ?? quickstart}
      />
    </div>
  );
}

type CTAPair = { primary: CTAAction; secondary: CTAAction };

type CardList = Section["cards"];

function Tile({ c, big = false }: { c: CardList[number]; big?: boolean }) {
  return (
    <>
      <IconTile icon={c.icon} big={big} className={big ? "mb-6" : "mb-4"} />
      <h3
        className={cn(
          "font-semibold tracking-[-0.02em]",
          big ? "text-[1.6rem] leading-tight" : "text-xl",
        )}
      >
        {c.title}
      </h3>
      <p
        className={cn(
          "mt-2 max-w-xl leading-relaxed text-text-secondary",
          big ? "text-[16.5px]" : "text-[15px]",
        )}
      >
        {c.body}
      </p>
    </>
  );
}

function Bento({ cards }: { cards: CardList }) {
  const big = (i: number) => i === 0 || i === 3;

  return (
    <div className="mt-12 grid gap-4 lg:grid-cols-3">
      {cards.map((c, i) => (
        <div
          key={c.title}
          className={cn(
            "relative overflow-hidden rounded-2xl border border-border bg-card p-8",
            big(i) && "lg:col-span-2",
            big(i) && "flex flex-col justify-end lg:min-h-[260px]",
          )}
        >
          {big(i) && <Glow className="-right-24 -top-24 h-72 w-72" />}
          <div
            className={cn(
              "relative",
              big(i) &&
                c.art &&
                "grid items-center gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]",
            )}
          >
            <div>
              <Tile c={c} big={big(i)} />
            </div>
            {big(i) && c.art && <CardArt art={c.art} />}
          </div>
        </div>
      ))}
    </div>
  );
}

function Featured({ cards }: { cards: CardList }) {
  const [first, ...rest] = cards;
  return (
    <div className="mt-12 grid gap-10 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.1fr)] lg:gap-14">
      <div className="rounded-2xl bg-gradient-to-br from-primary/70 via-border to-border p-px">
        <div className="relative h-full overflow-hidden rounded-[15px] bg-card p-10">
          <Glow className="-left-20 -top-28 h-80 w-80" strength={0.28} />
          <div className="relative">
            <Tile c={first} big />
            {first.art && (
              <div className="mt-8">
                <CardArt art={first.art} />
              </div>
            )}
          </div>
        </div>
      </div>
      <div className="relative border-t border-border">
        {rest.map((c) => (
          <div key={c.title} className="flex gap-5 border-b border-border py-6">
            <IconTile icon={c.icon} />
            <div>
              <h3 className="text-lg font-semibold tracking-[-0.02em]">
                {c.title}
              </h3>
              <p className="mt-1.5 text-[15px] leading-relaxed text-text-secondary">
                {c.body}
              </p>
            </div>
          </div>
        ))}
        <span
          aria-hidden="true"
          className="absolute -top-px left-0 h-px w-full bg-gradient-to-r from-primary to-border"
        />
      </div>
    </div>
  );
}

function Cards({ cards, grid }: { cards: CardList; grid: Grid }) {
  return grid === "bento" ? (
    <Bento cards={cards} />
  ) : (
    <Featured cards={cards} />
  );
}

/**
 * A section of cards: its intro, then its cards in the layout the section's grid names, as the
 * product page draws its feature groups. surface sets the section on the darker background.
 */
export function CardSection({
  section,
  surface = false,
  diagram,
}: {
  section: Section;
  surface?: boolean;
  diagram?: ReactNode;
}) {
  return (
    <PageSection
      eyebrow={section.eyebrow}
      title={section.title}
      lead={section.lead}
      surface={surface}
    >
      {diagram}
      <Cards cards={section.cards} grid={section.grid} />
    </PageSection>
  );
}

/**
 * The platform facts under every use case, as one strip near the end of /use-cases: how the agent
 * reconnects, what it runs on, the API and where ShellHub runs.
 */
export function PlatformStrip() {
  const platform = platformIn(useLocale());
  return (
    <section className="border-t border-border bg-surface">
      <div className="mx-auto grid max-w-7xl gap-10 px-4 py-20 sm:px-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,2.2fr)] lg:gap-16">
        <h2 className="text-[clamp(1.4rem,2.2vw,1.75rem)] font-semibold leading-tight tracking-[-0.02em]">
          {platform.title}
        </h2>
        <dl className="grid gap-x-8 gap-y-6 sm:grid-cols-2 lg:grid-cols-4">
          {platform.items.map((item) => (
            <div key={item.title} className="border-l border-border pl-5">
              <dt className="text-[15px] font-semibold">{item.title}</dt>
              <dd className="mt-1.5 text-sm leading-relaxed text-text-secondary">
                {item.body}
              </dd>
            </div>
          ))}
        </dl>
      </div>
    </section>
  );
}

/**
 * The opening of a page: the page's name as a small label the Markdown copy leaves out, the title
 * on the left, the lead and the calls to action on the right, and children under them, such as
 * the tiles that link to the page's sections. cta replaces the two default actions.
 */
export function PageHero({
  crumb,
  title,
  lead,
  cta,
  children,
}: {
  crumb: string;
  title: string;
  lead: string;
  cta?: CTAPair;
  children?: ReactNode;
}) {
  return (
    <header id="top" className="relative overflow-hidden pt-28 sm:pt-32">
      <PageGlow />
      <div
        className={cn(
          "relative mx-auto max-w-7xl px-4 sm:px-8",
          children ? "pb-20 sm:pb-24" : "pb-10 sm:pb-14",
        )}
      >
        <p data-markdown-skip className="text-[13px] text-text-muted">
          {crumb}
        </p>
        <div className="mt-6 grid gap-8 lg:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)] lg:items-end lg:gap-16">
          <h1 className="text-balance text-[clamp(2.4rem,5vw,4.2rem)] font-bold leading-[1.03] tracking-[-0.04em]">
            {title}
          </h1>
          <div>
            <p className="text-pretty text-[18px] leading-relaxed text-text-secondary">
              {lead}
            </p>
            <Buttons cta={cta} />
          </div>
        </div>
        {children}
      </div>
    </header>
  );
}

/**
 * The band that ends a page: a closing line, the line under it, which may carry links, and two
 * calls to action, starting on Cloud and following the quickstart unless cta names others.
 */
export function Closing({
  title,
  lead,
  cta,
}: {
  title: string;
  lead: ReactNode;
  cta?: CTAPair;
}) {
  return (
    <section className="relative overflow-hidden border-t border-border px-4 pb-32 pt-28 text-center sm:px-8 sm:pb-36 sm:pt-32">
      <Glow
        className="-bottom-[260px] left-1/2 h-[500px] w-[900px] -translate-x-1/2"
        strength={0.2}
      />
      <div className="relative">
        <h2 className="mx-auto max-w-[22ch] text-balance text-[clamp(2.2rem,4.6vw,3.8rem)] font-bold leading-[1.05] tracking-[-0.035em]">
          {title}
        </h2>
        <p className="mx-auto mt-5 max-w-xl text-[17px] text-text-secondary">
          {lead}
        </p>
        <Buttons cta={cta} centered />
      </div>
    </section>
  );
}

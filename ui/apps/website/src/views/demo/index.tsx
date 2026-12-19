import { useEffect, useId, useState } from "react";
import { PlayIcon } from "@heroicons/react/24/solid";
import { SiteLayout } from "@/components";
import { PageGlow } from "@/components/Glow";
import { PageTitle } from "@/components/PageTitle";
import { TextLink } from "@/components/TextLink";
import { demoOrigin, watchDemo } from "@/links";
import { useLocationSearch } from "@/lib/hydration";
import type { Intent } from "@/lib/salesLead";
import { useLocale } from "@/components/useLocale";
import { localeHref, type Locale } from "@/lib/locale";
import { m } from "@/paraglide/messages";
import { DemoForm } from "./DemoForm";
import { ExitOffer } from "./ExitOffer";
import { chapters, partsIn, totalMinutes } from "./watch/chapters";

const COPY: Record<
  Intent,
  (locale: Locale) => { title: string; lead: string }
> = {
  demo: (locale) => ({
    title: m.demo_title({}, { locale }),
    lead: m.demo_lead({}, { locale }),
  }),
  sales: (locale) => ({
    title: m.demo_sales_title({}, { locale }),
    lead: m.demo_sales_lead({}, { locale }),
  }),
};

function RecordedDemo() {
  const locale = useLocale();
  const titleId = useId();
  const summaryId = useId();
  return (
    <a
      href={localeHref(watchDemo("demo"), locale)}
      aria-labelledby={titleId}
      aria-describedby={summaryId}
      className="group mt-10 block max-w-md overflow-hidden rounded-2xl border border-border bg-card transition-colors hover:border-primary/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/40"
    >
      <span className="relative block aspect-video">
        <img
          src="/demo-poster.webp"
          alt=""
          width={960}
          height={540}
          className="h-full w-full object-cover opacity-70 transition-opacity group-hover:opacity-90"
        />
        <span className="absolute inset-0 flex items-center justify-center">
          <span className="flex h-14 w-14 items-center justify-center rounded-full bg-primary text-white shadow-lg transition-transform group-hover:scale-105">
            <PlayIcon aria-hidden="true" className="ml-0.5 h-6 w-6" />
          </span>
        </span>
      </span>
      <span className="block p-5">
        <span
          id={titleId}
          className="block font-semibold text-text-primary group-hover:text-primary"
        >
          {m.demo_card_title({}, { locale })}
        </span>
        <span id={summaryId} className="mt-1 block text-sm text-text-secondary">
          {m.demo_card_summary(
            {
              count: chapters.length,
              minutes: totalMinutes,
              parts: partsIn(locale)
                .map((p) => p.title.toLowerCase())
                .join(", "),
            },
            { locale },
          )}
        </span>
      </span>
    </a>
  );
}

/**
 * Demo renders the page that reaches the team, at /demo: the form, and beside it the recorded
 * demo for a visitor who would rather watch than talk, with the way to /help under it. ?intent=sales
 * titles it for sales, the browser tab included; any other intent, or none, asks for a demo. ?from
 * names the page that linked here, cut to 64 characters, and an empty or missing from goes out as
 * "direct". Both go out with the request. The page also offers the recorded demo as the pointer
 * leaves it, until the request is sent.
 */
export default function Demo() {
  const search = useLocationSearch();
  const locale = useLocale();
  const { page, intent } = demoOrigin(search);
  const copy = COPY[intent](locale);
  useEffect(() => {
    document.title = `${copy.title} | ShellHub`;
  }, [copy.title]);
  const [sent, setSent] = useState(false);

  return (
    <SiteLayout>
      <section className="relative overflow-clip pt-28 sm:pt-32">
        <PageGlow />
        <div className="relative mx-auto grid max-w-7xl gap-12 px-4 pb-24 sm:px-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.25fr)] lg:gap-16">
          <div className="lg:sticky lg:top-28 lg:self-start lg:pt-2">
            <PageTitle>{copy.title}</PageTitle>
            <p className="mt-5 max-w-md text-pretty text-[18px] leading-relaxed text-text-secondary">
              {copy.lead}
            </p>
            <RecordedDemo />
            <p className="mt-6 text-sm text-text-muted">
              {m.demo_support_before({}, { locale })}{" "}
              <TextLink href="/help">
                {m.demo_support_link({}, { locale })}
              </TextLink>
              .
            </p>
          </div>
          <div className="lg:self-start">
            <DemoForm origin={{ page, intent }} onSent={() => setSent(true)} />
          </div>
        </div>
      </section>
      <ExitOffer disabled={sent} />
    </SiteLayout>
  );
}

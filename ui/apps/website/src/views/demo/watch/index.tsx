import { ArrowRightIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { useState } from "react";
import { ActionButton, SiteLayout } from "@/components";
import { PageGlow } from "@/components/Glow";
import { PageTitle } from "@/components/PageTitle";
import { useLocale } from "@/components/useLocale";
import { track } from "@/lib/analytics";
import { useHydrated, useLocationSearch } from "@/lib/hydration";
import { DIRECT_VISIT, demoOrigin, startOnCloud, talkToSales } from "@/links";
import { m } from "@/paraglide/messages";
import { chapters, partsIn, totalMinutes, type Chapter } from "./chapters";

function duration(seconds: number): string {
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
}

function Player({
  chapter,
  autoplay,
}: {
  chapter: Chapter;
  autoplay: boolean;
}) {
  const query = new URLSearchParams({ rel: "0" });
  if (autoplay) query.set("autoplay", "1");
  return (
    <div className="aspect-video overflow-hidden rounded-xl border border-border bg-card shadow-showcase">
      {/* eslint-disable-next-line react/iframe-missing-sandbox -- the YouTube player needs allow-scripts with allow-same-origin, a pair the rule rejects even for a cross-origin frame */}
      <iframe
        key={chapter.video}
        src={`https://www.youtube-nocookie.com/embed/${chapter.video}?${query.toString()}`}
        title={chapter.title}
        allow="autoplay; encrypted-media; picture-in-picture; fullscreen"
        allowFullScreen
        className="h-full w-full"
      />
    </div>
  );
}

/**
 * Watch renders the recorded demo at /demo/watch, for whoever asked for a demo or chose to watch it
 * instead of booking a call: the chapters on the left, grouped by topic, and the chosen chapter's
 * video on the right, with its line and a way to the next chapter, or to Cloud after the last. It
 * opens on the first chapter, unplayed; a chapter picked from the list, or reached with the Next
 * button, starts playing. Every visit gets the way to sales except the link the team sends by
 * email, ?from=email, whose reader already asked. The button appears once the page has hydrated, so
 * the prerendered page never shows it to that reader.
 */
export default function Watch() {
  const locale = useLocale();
  const parts = partsIn(locale);
  const localChapters = parts.flatMap((p) => p.chapters);
  const [current, setCurrent] = useState(0);
  const [picked, setPicked] = useState(false);
  const { page } = demoOrigin(useLocationSearch());
  const invited = page === "email";
  const hydrated = useHydrated();
  const chapter = localChapters[current];
  const next = localChapters[current + 1];
  const play = (index: number) => {
    if (picked && index === current) return;
    setCurrent(index);
    setPicked(true);
    track({
      event: "demo_chapter_play",
      params: { chapter: chapters[index].title, index },
    });
  };

  return (
    <SiteLayout>
      <section className="relative overflow-clip pt-28 sm:pt-32">
        <PageGlow />
        <div className="relative mx-auto max-w-7xl px-4 pb-24 sm:px-8">
          <PageTitle>
            {m.watch_title({ count: chapters.length }, { locale })}
          </PageTitle>
          <p className="mt-5 max-w-2xl text-pretty text-[18px] leading-relaxed text-text-secondary">
            {m.watch_lead({ minutes: totalMinutes }, { locale })}
          </p>

          <div className="mt-12 grid gap-10 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.9fr)] lg:gap-12">
            <section
              aria-label={m.watch_now_playing({}, { locale })}
              className="lg:order-2"
            >
              <div className="lg:sticky lg:top-28">
                <Player chapter={chapter} autoplay={picked} />
                <div className="mt-6">
                  <p className="font-mono text-xs text-text-muted">
                    {m.watch_chapter_of(
                      { index: current + 1, count: chapters.length },
                      { locale },
                    )}{" "}
                    · {duration(chapter.seconds)}
                  </p>
                  <h2 className="mt-2 text-xl font-semibold">
                    {chapter.title}
                  </h2>
                  <p className="mt-2 max-w-2xl text-[15px] leading-relaxed text-text-secondary">
                    {chapter.body}
                  </p>
                  <div className="mt-6 flex flex-wrap items-center gap-x-6 gap-y-3">
                    {hydrated && !invited && (
                      <ActionButton
                        action={talkToSales(
                          page === DIRECT_VISIT ? "demo-watch" : page,
                          locale,
                        )}
                        size="lg"
                      />
                    )}
                    {next ? (
                      <button
                        type="button"
                        onClick={() => play(current + 1)}
                        className="group inline-flex items-center gap-1.5 text-[15px] font-medium text-primary hover:underline"
                      >
                        {m.watch_next({ title: next.title }, { locale })}
                        <ArrowRightIcon
                          aria-hidden="true"
                          strokeWidth={2}
                          className="size-3.5 transition-transform group-hover:translate-x-0.5"
                        />
                      </button>
                    ) : (
                      <a
                        href={startOnCloud(locale).href}
                        className="text-[15px] font-medium text-primary hover:underline"
                      >
                        {startOnCloud(locale).label}
                      </a>
                    )}
                  </div>
                </div>
              </div>
            </section>

            <nav
              aria-label={m.watch_chapters({}, { locale })}
              className="lg:order-1"
            >
              {parts.map((part) => (
                <div key={part.title} className="mb-8 last:mb-0">
                  <h2 className="mb-2 text-sm font-semibold text-text-primary">
                    {part.title}
                  </h2>
                  <ol className="space-y-1">
                    {part.chapters.map((c) => {
                      const index = localChapters.indexOf(c);
                      const active = index === current;
                      return (
                        <li key={c.video}>
                          <button
                            type="button"
                            aria-current={active ? "true" : undefined}
                            onClick={() => play(index)}
                            className={cn(
                              "-mx-3 flex w-[calc(100%+1.5rem)] items-baseline gap-3 rounded-lg border px-3 py-2 text-left transition-colors",
                              active
                                ? "border-primary/30 bg-primary/[0.08]"
                                : "border-transparent hover:bg-hover-subtle",
                            )}
                          >
                            <span
                              className={cn(
                                "w-5 shrink-0 font-mono text-xs",
                                active ? "text-primary" : "text-text-muted",
                              )}
                            >
                              {index + 1}
                            </span>
                            <span className="min-w-0 flex-1">
                              <span
                                className={cn(
                                  "block text-[15px] font-medium",
                                  active ? "text-primary" : "text-text-primary",
                                )}
                              >
                                {c.title}
                              </span>
                            </span>
                            <span className="shrink-0 font-mono text-xs text-text-muted">
                              {duration(c.seconds)}
                            </span>
                          </button>
                        </li>
                      );
                    })}
                  </ol>
                </div>
              ))}
            </nav>
          </div>
        </div>
      </section>
    </SiteLayout>
  );
}

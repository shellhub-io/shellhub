import { useEffect, useRef, type ReactNode } from "react";
import { cn } from "@shellhub/design-system/cn";
import { Reveal } from "@shellhub/design-system/components";
import { useReducedMotion } from "@/lib/motion";

type Emphasis = "strong" | "light";

/** Milestone is one entry on the line. Its year keys the list, so no two milestones share one. */
export type Milestone = [year: string, event: ReactNode, emphasis?: Emphasis];

const STYLE: Record<
  Emphasis | "plain",
  { dot: string; year: string; event: string }
> = {
  strong: {
    dot: "-left-[3px] top-0.5 h-[21px] w-[21px] ring-4 ring-primary/20",
    year: "text-base font-semibold",
    event: "text-lg font-semibold text-text-primary",
  },
  light: {
    dot: "left-0 top-1 h-[15px] w-[15px]",
    year: "text-sm",
    event: "text-[15px] font-medium text-text-primary",
  },
  plain: {
    dot: "left-0 top-1 h-[15px] w-[15px]",
    year: "text-sm",
    event: "text-[15px] text-text-secondary",
  },
};

const READING_LINE = 0.6;

/**
 * Timeline renders milestones on a vertical line that fills in as the page scrolls past it: the
 * filled part ends at a reading line across the viewport, each dot lights once the line reaches
 * it, and each milestone fades in when it enters the view. A reader who prefers reduced motion
 * sees the line full and every dot lit.
 */
export function Timeline({ milestones }: { milestones: Milestone[] }) {
  const list = useRef<HTMLOListElement>(null);
  const fill = useRef<HTMLDivElement>(null);
  const reducedMotion = useReducedMotion();

  useEffect(() => {
    const ol = list.current;
    const bar = fill.current;
    if (!ol || !bar) return;
    const dots = [...ol.querySelectorAll<HTMLElement>("[data-dot]")];

    if (reducedMotion) {
      bar.style.height = "100%";
      dots.forEach((d) => (d.dataset.lit = "true"));
      return;
    }

    let frame = 0;
    const update = () => {
      frame = 0;
      const line = window.innerHeight * READING_LINE;
      const box = ol.getBoundingClientRect();
      const reached = Math.min(Math.max(line - box.top, 0), box.height);
      bar.style.height = `${Math.min(reached, bar.parentElement?.clientHeight ?? reached)}px`;
      dots.forEach((d) => {
        d.dataset.lit = String(d.getBoundingClientRect().top <= line);
      });
    };
    const schedule = () => {
      if (!frame) frame = requestAnimationFrame(update);
    };

    update();
    window.addEventListener("scroll", schedule, { passive: true });
    window.addEventListener("resize", schedule);
    return () => {
      window.removeEventListener("scroll", schedule);
      window.removeEventListener("resize", schedule);
      if (frame) cancelAnimationFrame(frame);
    };
  }, [reducedMotion, milestones]);

  return (
    <div className="relative mt-12">
      <div
        className="absolute bottom-2 left-[7px] top-2 w-px bg-border"
        aria-hidden="true"
      >
        <div
          ref={fill}
          className="absolute left-0 top-0 w-px bg-primary"
          style={{ height: 0 }}
        />
      </div>
      <ol ref={list} className="space-y-8">
        {milestones.map(([year, event, emphasis]) => {
          const style = STYLE[emphasis ?? "plain"];
          return (
            <li key={year} className="relative pl-10">
              <span
                data-dot
                className={cn(
                  "absolute rounded-full border-2 border-border bg-surface transition-colors duration-300 data-[lit=true]:border-primary data-[lit=true]:bg-primary",
                  style.dot,
                )}
                aria-hidden="true"
              />
              <Reveal>
                <p className={cn("font-mono text-primary", style.year)}>
                  {year}
                </p>
                <p
                  className={cn("mt-1 max-w-2xl leading-relaxed", style.event)}
                >
                  {event}
                </p>
              </Reveal>
            </li>
          );
        })}
      </ol>
    </div>
  );
}

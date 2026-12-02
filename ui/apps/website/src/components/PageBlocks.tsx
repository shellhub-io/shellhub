import type { ReactNode } from "react";
import { cn } from "@shellhub/design-system/cn";
import { SectionIntro } from "./SectionIntro";

/**
 * A content section of a page, opened by a SectionIntro. surface alternates the band so
 * consecutive sections stay apart. children follow the intro as they are, so each one sets its
 * own distance from it.
 */
export function PageSection({
  eyebrow,
  title,
  lead,
  surface = false,
  children,
}: {
  eyebrow: string;
  title: ReactNode;
  lead?: ReactNode;
  surface?: boolean;
  children?: ReactNode;
}) {
  return (
    <section
      className={cn(
        "border-t border-border",
        surface ? "bg-surface" : "bg-background",
      )}
    >
      <div className="mx-auto max-w-7xl px-4 py-24 sm:px-8">
        <SectionIntro eyebrow={eyebrow} title={title} lead={lead} />
        {children}
      </div>
    </section>
  );
}

/**
 * A grid of short ruled items, two or three across, each a title and a sentence or two, with an
 * optional label set small above the title.
 */
export function RuledGrid({
  items,
  columns = 3,
}: {
  items: { title: string; body: ReactNode; label?: string }[];
  columns?: 2 | 3;
}) {
  return (
    <div
      className={cn(
        "grid border-t border-border",
        columns === 3 ? "md:grid-cols-3" : "sm:grid-cols-2",
      )}
    >
      {items.map((it) => (
        <div
          key={it.title}
          className={cn(
            "border-b border-border py-7 pr-8",
            columns === 3
              ? "md:[&:not(:nth-child(3n+1))]:pl-8"
              : "sm:[&:nth-child(2n)]:pl-8",
          )}
        >
          {it.label && (
            <p className="mb-2 font-mono text-2xs font-semibold uppercase tracking-label text-text-muted">
              {it.label}
            </p>
          )}
          <h3 className="text-lg font-semibold tracking-[-0.02em]">
            {it.title}
          </h3>
          <div className="mt-2 text-[15px] leading-relaxed text-text-secondary">
            {it.body}
          </div>
        </div>
      ))}
    </div>
  );
}

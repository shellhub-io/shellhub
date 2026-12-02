import type { ReactNode } from "react";

/**
 * The left-aligned eyebrow, heading and lead that open a content section, on the landing and in
 * every PageSection. Heroes and closing calls to action have their own layout and do not use it.
 */
export function SectionIntro({
  eyebrow,
  title,
  lead,
}: {
  eyebrow: string;
  title: ReactNode;
  lead?: ReactNode;
}) {
  return (
    <div>
      <p
        data-markdown-skip
        className="mb-3 font-mono text-2xs font-semibold uppercase tracking-label text-primary"
      >
        {eyebrow}
      </p>
      <h2 className="max-w-3xl text-balance text-[clamp(1.9rem,3.4vw,2.8rem)] font-bold leading-tight tracking-[-0.03em]">
        {title}
      </h2>
      {lead && (
        <p className="mt-3.5 max-w-2xl text-pretty text-[17px] leading-relaxed text-text-secondary">
          {lead}
        </p>
      )}
    </div>
  );
}

import { cn } from "@shellhub/design-system/cn";

const TONES = {
  urgent: "bg-[rgb(var(--f-sun))] text-[rgb(var(--f-sun-ink))]",
  open: "bg-primary/10 text-primary",
  quiet: "bg-text-muted/15 text-text-secondary",
};

/**
 * The state of a row in a word. urgent is for one that goes nowhere until somebody acts.
 */
export default function Tag({
  tone,
  className,
  children,
}: {
  tone: keyof typeof TONES;
  className?: string;
  children: string;
}) {
  return (
    <span
      className={cn(
        "inline-block rounded-full px-2.5 py-0.5 text-xs font-semibold",
        TONES[tone],
        className,
      )}
    >
      {children}
    </span>
  );
}

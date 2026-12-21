import { cn } from "./cn";

/**
 * Diameter of a StatusDot: sm for a dense table row, md beside a heading.
 */
export type StatusDotSize = "sm" | "md";

/**
 * Props of StatusDot.
 */
export interface StatusDotProps {
  online?: boolean;
  size?: StatusDotSize;
  className?: string;
}

const sizeClasses: Record<StatusDotSize, string> = {
  sm: "h-1.5 w-1.5",
  md: "h-2.5 w-2.5",
};

/**
 * Connectivity dot: a glowing pulse when online, a flat muted dot when not. Both carry a
 * role and a label, so the state reaches a reader that cannot see the colour.
 */
export function StatusDot({
  online = true,
  size = "md",
  className,
}: StatusDotProps) {
  const sizeClass = sizeClasses[size];

  if (!online) {
    return (
      <span
        className={cn(
          "block rounded-full",
          sizeClass,
          "bg-text-muted/30",
          className,
        )}
        aria-label="Offline"
        // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- the image is a styled span, not a file an <img> could load
        role="img"
      />
    );
  }

  return (
    <span
      className={cn("relative flex", sizeClass, className)}
      aria-label="Online"
      // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- the image is a styled span, not a file an <img> could load
      role="img"
    >
      <span className="animate-ping absolute inline-flex h-full w-full rounded-full opacity-40 bg-accent-green" />
      <span className="relative inline-flex rounded-full h-full w-full bg-accent-green shadow-[0_0_6px_rgba(130,165,104,0.4)]" />
    </span>
  );
}

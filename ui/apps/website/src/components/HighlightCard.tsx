import { cn } from "@shellhub/design-system/cn";

type HighlightCardProps = React.ComponentPropsWithoutRef<"div">;

/**
 * A bordered card that glows in the primary colour, for the one item on a page meant to draw
 * the eye. Remaining props are spread onto the div, so a caller can attach ids and handlers.
 */
export function HighlightCard({
  className,
  children,
  ...props
}: HighlightCardProps) {
  return (
    <div
      className={cn(
        "relative bg-card border rounded-xl overflow-hidden transition-all duration-300",
        "border-primary/30 hover:border-primary/50 shadow-[0_0_40px_theme(colors.primary.DEFAULT/10%)]",
        className,
      )}
      {...props}
    >
      <div className="absolute inset-0 bg-gradient-to-br via-transparent to-transparent pointer-events-none from-primary/[0.06]" />
      {children}
    </div>
  );
}

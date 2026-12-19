import { cn } from "@shellhub/design-system/cn";

type HighlightCardColor =
  | "primary"
  | "accent-cyan"
  | "accent-green"
  | "accent-blue"
  | "accent-yellow";

interface HighlightCardProps extends React.ComponentPropsWithoutRef<"div"> {
  color: HighlightCardColor;
}

const colorStyles: Record<
  HighlightCardColor,
  { card: string; gradient: string }
> = {
  primary: {
    card: "border-primary/30 hover:border-primary/50 shadow-[0_0_40px_theme(colors.primary.DEFAULT/10%)]",
    gradient: "from-primary/[0.06]",
  },
  "accent-cyan": {
    card: "border-accent-cyan/30 hover:border-accent-cyan/50 shadow-[0_0_40px_theme(colors.accent.cyan/8%)]",
    gradient: "from-accent-cyan/[0.06]",
  },
  "accent-green": {
    card: "border-accent-green/30 hover:border-accent-green/50 shadow-[0_0_40px_theme(colors.accent.green/8%)]",
    gradient: "from-accent-green/[0.06]",
  },
  "accent-blue": {
    card: "border-accent-blue/30 hover:border-accent-blue/50 shadow-[0_0_40px_theme(colors.accent.blue/6%)]",
    gradient: "from-accent-blue/[0.06]",
  },
  "accent-yellow": {
    card: "border-accent-yellow/30 hover:border-accent-yellow/50 shadow-[0_0_40px_theme(colors.accent.yellow/6%)]",
    gradient: "from-accent-yellow/[0.06]",
  },
};

/**
 * A bordered card that glows in one palette colour, for the one item on a page meant to draw
 * the eye. Remaining props are spread onto the div, so a caller can attach ids and handlers.
 */
export function HighlightCard({
  color,
  className,
  children,
  ...props
}: HighlightCardProps) {
  const styles = colorStyles[color];

  return (
    <div
      className={cn(
        "relative bg-card border rounded-xl overflow-hidden transition-all duration-300",
        styles.card,
        className,
      )}
      {...props}
    >
      <div
        className={cn(
          "absolute inset-0 bg-gradient-to-br via-transparent to-transparent pointer-events-none",
          styles.gradient,
        )}
      />
      {children}
    </div>
  );
}

export type { HighlightCardColor, HighlightCardProps };

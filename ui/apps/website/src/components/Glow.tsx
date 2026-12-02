import { cn } from "@shellhub/design-system/cn";
import { C } from "@shellhub/design-system/constants";
import { withAlpha } from "@/lib/color";

/**
 * A soft circle of the brand colour behind a hero, a highlighted card or a closing band. className
 * places and sizes it inside a relatively positioned parent; strength is the colour's opacity at
 * the centre, fading to nothing at 70% of the radius. It never takes pointer events and is hidden
 * from assistive technology.
 */
export function Glow({
  className,
  strength = 0.22,
}: {
  className: string;
  strength?: number;
}) {
  return (
    <div
      aria-hidden="true"
      className={cn("pointer-events-none absolute", className)}
      style={{
        backgroundImage: `radial-gradient(closest-side, ${withAlpha(C.primary, strength)}, transparent 70%)`,
      }}
    />
  );
}

/**
 * PageGlow is the glow at the top of the hero that PageHero, the demo and recorded-demo pages and
 * the 404 page share, placed the same on each, in a relatively positioned parent. The landing and
 * getting-started heroes draw theirs with GlowOrbs.
 */
export function PageGlow() {
  return (
    <Glow className="-top-40 left-1/2 h-[620px] w-[1200px] -translate-x-1/2" />
  );
}

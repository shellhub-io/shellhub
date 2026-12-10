import type { ComponentType, SVGProps } from "react";
import { cn } from "@shellhub/design-system/cn";

/**
 * An icon in its tinted square, opening a feature card or a card on /help. big is the larger
 * tile, for a card that leads with its icon. The icon is decorative, since the card's title names
 * what it stands for.
 */
export function IconTile({
  icon: Icon,
  big = false,
  className,
}: {
  icon: ComponentType<SVGProps<SVGSVGElement>>;
  big?: boolean;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "flex shrink-0 items-center justify-center rounded-lg border border-primary/25 bg-primary/[0.08]",
        big ? "h-12 w-12" : "h-10 w-10",
        className,
      )}
    >
      <Icon
        aria-hidden="true"
        className={cn("text-primary", big ? "h-6 w-6" : "h-5 w-5")}
      />
    </div>
  );
}

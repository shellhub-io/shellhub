import { cn } from "@shellhub/design-system/cn";
import type { CSSProperties } from "react";
import { ActionButton } from "@/components";
import { useLocale } from "@/components/useLocale";
import { requestDemo, startOnCloud, type ContactAction } from "@/links";

/**
 * The landing page's pair of actions, Cloud first and a way to reach the team second, written
 * once so the hero and the closing offer the same choice. contact is that second action, a demo
 * request from the landing page unless the caller names its own. className and style go on the
 * row, for a caller's spacing or entrance animation.
 */
export function LandingActions({
  contact,
  className,
  style,
}: {
  contact?: ContactAction;
  className?: string;
  style?: CSSProperties;
}) {
  const locale = useLocale();
  return (
    <div
      className={cn("flex flex-wrap justify-center gap-3", className)}
      style={style}
    >
      <ActionButton action={startOnCloud(locale)} />
      <ActionButton
        variant="outline"
        className="border-white/15 text-text-primary"
        action={contact ?? requestDemo("home", locale)}
      />
    </div>
  );
}

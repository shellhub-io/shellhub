import type { ReactNode } from "react";
import { cn } from "./cn";

const DOT = "rounded-full w-2.5 h-2.5";

/**
 * Props of WindowChrome. title is the muted label after the dots, and titleBarSlot sits at the
 * bar's right end, where a command's copy button goes.
 */
export interface WindowChromeProps {
  title?: string;
  titleBarSlot?: ReactNode;
  children?: ReactNode;
}

/**
 * Decorative terminal frame around a shell command. It draws a title bar and nothing more:
 * the dots do not close, minimise or resize anything.
 */
export function WindowChrome({
  title,
  titleBarSlot,
  children,
}: WindowChromeProps) {
  return (
    <div className="rounded-xl border border-border bg-surface overflow-hidden">
      <div className="flex items-center gap-2 px-4 py-3 border-b border-border">
        <div className="flex items-center gap-1.5 shrink-0">
          <span className={cn(DOT, "bg-accent-red/60")} />
          <span className={cn(DOT, "bg-accent-yellow/60")} />
          <span className={cn(DOT, "bg-accent-green/60")} />
        </div>

        <div className="flex flex-1 items-center min-w-0">
          {title && (
            <span className="text-2xs text-text-muted font-mono truncate">
              {title}
            </span>
          )}
        </div>

        {titleBarSlot && (
          <div className="flex items-center gap-1 shrink-0">{titleBarSlot}</div>
        )}
      </div>

      <div data-code className="relative p-5 font-mono text-xs leading-relaxed">
        {children}
      </div>
    </div>
  );
}

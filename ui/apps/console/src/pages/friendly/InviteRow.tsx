import { EnvelopeIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import type { ReactNode } from "react";

/**
 * Someone who is not in the team yet, as a row lined up with the members' table: who and in what
 * role, a tag with the state and a line on it, and children as what can be done. urgent tints the
 * row, for one that goes nowhere until somebody acts, and quiet greys the tag. On a phone the parts stack.
 */
export default function InviteRow({
  who,
  detail,
  tag,
  state,
  urgent = false,
  quiet = false,
  children,
}: {
  who: string;
  detail: string;
  tag: string;
  state: string;
  urgent?: boolean;
  quiet?: boolean;
  children: ReactNode;
}) {
  return (
    <li
      className={cn(
        "grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 px-3 py-4 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] sm:gap-x-0 sm:px-0 sm:py-3.5 lg:grid-cols-[32%_minmax(0,1fr)_auto]",
        urgent && "bg-[rgb(var(--f-sun-bg))]",
      )}
    >
      <div className="flex min-w-0 items-center gap-3 max-sm:contents sm:pl-3">
        <span
          className={cn(
            "flex size-10 shrink-0 items-center justify-center rounded-full max-sm:hidden",
            urgent
              ? "bg-surface text-accent-yellow"
              : "bg-card text-text-secondary",
          )}
        >
          <EnvelopeIcon className="size-5" />
        </span>
        <div className="min-w-0 max-sm:contents">
          <p className="break-words font-semibold text-text-primary">{who}</p>
          <p className="break-words text-sm text-text-secondary max-sm:order-3 max-sm:col-span-2 max-sm:mt-1">
            {detail}
          </p>
        </div>
      </div>
      <div className="min-w-0 max-sm:contents sm:px-4">
        <span
          className={cn(
            "inline-block rounded-full px-2.5 py-0.5 text-xs font-semibold max-sm:order-2",
            urgent
              ? "bg-[rgb(var(--f-sun))] text-[rgb(var(--f-sun-ink))]"
              : quiet
                ? "bg-text-muted/15 text-text-secondary"
                : "bg-primary/10 text-primary",
          )}
        >
          {tag}
        </span>
        <p className="text-sm text-text-secondary max-sm:order-4 max-sm:col-span-2 sm:mt-1">
          {state}
        </p>
      </div>
      <div className="friendly-actions flex items-center gap-1.5 max-sm:order-5 max-sm:col-span-2 max-sm:mt-3.5 sm:justify-end sm:pr-3">
        {children}
      </div>
    </li>
  );
}

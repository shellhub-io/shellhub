import { CheckIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import type { ReactNode } from "react";

/**
 * A sequence to follow from top to bottom, holding Step items that number themselves.
 */
export function Steps({ children }: { children: ReactNode }) {
  return <ol className="friendly-steps">{children}</ol>;
}

/**
 * One step: what to do, a line about it, and the controls for it. done trades its number for a
 * check.
 */
export function Step({
  title,
  hint,
  done = false,
  children,
}: {
  title: string;
  hint?: ReactNode;
  done?: boolean;
  children?: ReactNode;
}) {
  return (
    <li>
      <span
        aria-hidden="true"
        className={cn("friendly-step-mark", done && "friendly-step-done")}
      >
        {done && <CheckIcon className="h-5 w-5" strokeWidth={2.5} />}
      </span>
      <div className="min-w-0 flex-1 pb-9 pt-0.5">
        <h2 className="text-xl font-semibold text-text-primary">{title}</h2>
        {hint && <p className="mt-0.5 text-text-secondary">{hint}</p>}
        {children && <div className="mt-3">{children}</div>}
      </div>
    </li>
  );
}

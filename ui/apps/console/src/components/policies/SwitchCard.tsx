import { cn } from "@shellhub/design-system/cn";
import { useId, type ReactNode } from "react";

/**
 * A switch with what it turns on spelled out beside it. The warning tone is for one that gives away
 * more than it seems. children go under the switch, inside the card.
 */
export default function SwitchCard({
  icon,
  label,
  description,
  checked,
  onChange,
  tone = "primary",
  children,
}: {
  icon: ReactNode;
  label: string;
  description: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
  tone?: "primary" | "warning";
  children?: ReactNode;
}) {
  const id = useId();
  const warns = tone === "warning";

  return (
    <div
      className={cn(
        "border rounded-xl transition-colors",
        !checked && "border-border bg-card hover:border-border-light",
        checked && !warns && "border-primary/40 bg-primary/[0.06]",
        checked && warns && "border-accent-yellow/50 bg-accent-yellow/[0.08]",
      )}
    >
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        aria-labelledby={`${id}-label`}
        aria-describedby={`${id}-description`}
        onClick={() => onChange(!checked)}
        className="w-full flex items-center gap-3 px-3.5 py-3 text-left"
      >
        <span
          className={cn(
            "grid place-items-center w-8 h-8 rounded-lg bg-surface shrink-0 [&>svg]:w-4 [&>svg]:h-4",
            !checked && "text-text-secondary",
            checked && (warns ? "text-accent-yellow" : "text-primary"),
          )}
        >
          {icon}
        </span>
        <span className="min-w-0">
          <span
            id={`${id}-label`}
            className="block text-sm font-semibold text-text-primary"
          >
            {label}
          </span>
          <span
            id={`${id}-description`}
            className="block text-xs text-text-muted"
          >
            {description}
          </span>
        </span>
        <span
          className={cn(
            "relative ml-auto inline-flex h-5 w-9 items-center rounded-full transition-colors shrink-0",
            !checked && "bg-border-light",
            checked && (warns ? "bg-accent-yellow" : "bg-primary"),
          )}
        >
          <span
            className={cn(
              "inline-block h-4 w-4 transform rounded-full bg-white transition-transform",
              checked ? "translate-x-4" : "translate-x-0.5",
            )}
          />
        </span>
      </button>
      {children}
    </div>
  );
}

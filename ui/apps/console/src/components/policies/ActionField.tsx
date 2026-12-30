import { ShieldCheckIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { PolicyLabel } from "./formParts";

type Action = "allow" | "deny";

/**
 * Picks a policy's action, and says that a deny wins over every allow while it is picked.
 */
export default function ActionField({
  value,
  onChange,
}: {
  value: Action;
  onChange: (action: Action) => void;
}) {
  return (
    <div>
      <PolicyLabel hint="Allow grants the access below; deny blocks it and wins over any allow.">
        Action
      </PolicyLabel>
      <fieldset
        aria-label="Policy action"
        className="min-w-0 inline-flex bg-card border border-border rounded-lg p-0.5 gap-0.5"
      >
        {(["allow", "deny"] as const).map((action) => (
          <button
            key={action}
            type="button"
            aria-pressed={value === action}
            onClick={() => onChange(action)}
            className={cn(
              "flex items-center justify-center gap-2 px-4 py-1.5 rounded-md text-sm font-medium transition-colors",
              value !== action && "text-text-secondary hover:text-text-primary",
              value === action &&
                (action === "allow"
                  ? "bg-accent-green/15 text-accent-green"
                  : "bg-accent-red/15 text-accent-red"),
            )}
          >
            <span
              className={cn(
                "w-1.5 h-1.5 rounded-full",
                value === action ? "bg-current" : "bg-text-muted",
              )}
            />
            {action === "allow" ? "Allow" : "Deny"}
          </button>
        ))}
      </fieldset>
      {value === "deny" && (
        <p className="mt-1.5 text-xs text-accent-red flex items-center gap-1.5">
          <ShieldCheckIcon className="w-3.5 h-3.5" strokeWidth={2} />
          Deny wins. It is evaluated before every allow.
        </p>
      )}
    </div>
  );
}

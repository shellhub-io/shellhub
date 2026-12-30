import { CheckIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { PolicyLabel } from "@/components/policies/formParts";
import { OPERATIONS, type Operation } from "./containerPolicySchema";

/**
 * What a container policy grants besides viewing. Manage brings operate with it.
 */
export default function OperationsField({
  value,
  onChange,
}: {
  value: Operation[];
  onChange: (operations: Operation[]) => void;
}) {
  const isImplied = (operation: Operation) =>
    operation === "operate" && value.includes("manage");

  const toggle = (operation: Operation) =>
    onChange(
      OPERATIONS.map((o) => o.value).filter((o) =>
        o === operation ? !value.includes(o) : value.includes(o),
      ),
    );

  return (
    <div>
      <PolicyLabel hint="They can always inspect them and read their logs. Pick what else they may do.">
        Operations
      </PolicyLabel>
      <div className="grid gap-2 sm:grid-cols-3">
        {OPERATIONS.map(({ value: operation, label, description }) => {
          const on = value.includes(operation) || isImplied(operation);
          return (
            <button
              key={operation}
              type="button"
              aria-pressed={on}
              disabled={isImplied(operation)}
              onClick={() => toggle(operation)}
              className={cn(
                "flex flex-col gap-0.5 p-3 border rounded-xl text-left transition-colors disabled:cursor-default",
                on
                  ? "border-primary/40 bg-primary/[0.06]"
                  : "border-border bg-card hover:border-border-light",
              )}
            >
              <span className="flex items-center justify-between text-sm font-semibold text-text-primary">
                {label}
                {on && (
                  <CheckIcon
                    className="w-4 h-4 text-primary"
                    strokeWidth={2.5}
                  />
                )}
              </span>
              <span className="text-xs text-text-muted">{description}</span>
            </button>
          );
        })}
      </div>
    </div>
  );
}

import { CheckIcon, ChevronDownIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Dropdown } from "@shellhub/design-system/primitives";
import { useState, type ReactNode } from "react";
import { LABEL, LABEL_BASE } from "@/utils/styles";

/**
 * The heading of a policy form field that no single input is labelled by, with an optional hint under
 * it.
 */
export function PolicyLabel({
  children,
  hint,
}: {
  children: ReactNode;
  hint?: string;
}) {
  if (!hint) {
    return <span className={LABEL}>{children}</span>;
  }

  return (
    <span className="block mb-1.5">
      <span className={LABEL_BASE}>{children}</span>
      <span className="block mt-1 text-xs font-normal normal-case tracking-normal text-text-muted">
        {hint}
      </span>
    </span>
  );
}

/**
 * A field that shows what is picked and opens a panel to pick from. The panel receives a function that
 * closes it.
 */
export function PickerBox({
  trigger,
  children,
}: {
  trigger: ReactNode;
  children: (close: () => void) => ReactNode;
}) {
  const [open, setOpen] = useState(false);

  return (
    <Dropdown mode="content" open={open} onOpenChange={setOpen}>
      <Dropdown.Trigger>
        <button
          type="button"
          className={cn(
            "w-full min-h-[44px] flex flex-wrap items-center gap-1.5 px-3 py-2 bg-card border rounded-lg text-left transition-colors",
            open
              ? "border-primary/60"
              : "border-border hover:border-border-light",
          )}
        >
          {trigger}
          <ChevronDownIcon
            className="w-4 h-4 text-text-muted ml-auto shrink-0"
            strokeWidth={2}
          />
        </button>
      </Dropdown.Trigger>

      <Dropdown.Panel className="w-[var(--reference-width)] bg-card border border-border-light rounded-xl shadow-2xl overflow-hidden">
        {children(() => setOpen(false))}
      </Dropdown.Panel>
    </Dropdown>
  );
}

/**
 * One option of a PickerBox panel, with a check when it is the picked one.
 */
export function PickerRow({
  icon,
  label,
  sub,
  meta,
  selected,
  onClick,
}: {
  icon: ReactNode;
  label: ReactNode;
  sub?: string;
  meta?: ReactNode;
  selected: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        "w-full flex items-center gap-2.5 px-2 py-2 rounded-lg text-left transition-colors",
        selected ? "bg-primary/10" : "hover:bg-primary/10",
      )}
    >
      <span className="grid place-items-center w-6 h-6 rounded-md bg-card text-text-secondary shrink-0">
        {icon}
      </span>
      <span className="min-w-0">
        <span className="block text-sm text-text-primary truncate">
          {label}
        </span>
        {sub && (
          <span className="block text-xs text-text-muted truncate">{sub}</span>
        )}
      </span>
      {meta && (
        <span className="ml-auto text-xs text-text-muted flex items-center gap-1.5">
          {meta}
        </span>
      )}
      <CheckIcon
        className={cn(
          "w-4 h-4 text-primary shrink-0",
          selected ? "opacity-100" : "opacity-0",
          meta ? "" : "ml-auto",
        )}
        strokeWidth={2.5}
      />
    </button>
  );
}

/**
 * What a PickerBox shows as picked, with an optional count beside it.
 */
export function PickerPill({
  icon,
  children,
  count,
}: {
  icon: ReactNode;
  children: ReactNode;
  count?: number;
}) {
  return (
    <span className="inline-flex items-center gap-1.5 px-2 py-0.5 text-xs rounded-md font-medium bg-primary/10 text-primary">
      {icon}
      {children}
      {count !== undefined && <span className="text-text-muted">{count}</span>}
    </span>
  );
}

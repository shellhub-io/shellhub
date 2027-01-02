import { CheckIcon, ChevronDownIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Dropdown } from "@shellhub/design-system/primitives";
import { useState, type ReactNode } from "react";

/**
 * A choice of a PickFilter. Its label is shown and is what the panel's own search matches. Its value
 * must not be empty, because PickFilter keeps "" for the row that means any.
 */
export interface PickOption {
  value: string;
  label: string;
}

/**
 * A filter that keeps the list to one value, or to any when it is empty. The panel filters its
 * options by what is typed; a caller that passes onSearch searches elsewhere and hands back the
 * options that match.
 */
export default function PickFilter({
  icon,
  label,
  anyLabel,
  value,
  selectedLabel,
  options,
  onChange,
  onSearch,
}: {
  icon: ReactNode;
  label: string;
  anyLabel: string;
  value: string;
  selectedLabel?: string;
  options: PickOption[];
  onChange: (value: string) => void;
  onSearch?: (text: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");

  const search = (next: string) => {
    setText(next);
    onSearch?.(next.trim());
  };
  const shown = onSearch
    ? options
    : options.filter((o) =>
        o.label.toLowerCase().includes(text.trim().toLowerCase()),
      );
  const pick = (next: string) => {
    onChange(next);
    setOpen(false);
    search("");
  };

  return (
    <Dropdown mode="content" portal open={open} onOpenChange={setOpen}>
      <Dropdown.Trigger>
        <button
          type="button"
          aria-label={`${label}: ${value ? selectedLabel : anyLabel}`}
          className={cn(
            "flex items-center gap-1.5 h-9 px-3 max-w-56 text-xs font-medium rounded-md border transition-colors [&>svg]:w-3.5 [&>svg]:h-3.5 [&>svg]:shrink-0",
            value
              ? "bg-primary/10 text-primary border-primary/25"
              : "bg-card text-text-secondary border-border hover:text-text-primary",
          )}
        >
          {icon}
          <span className="truncate">{value ? selectedLabel : anyLabel}</span>
          <ChevronDownIcon strokeWidth={2} />
        </button>
      </Dropdown.Trigger>
      <Dropdown.Panel aria-label={label} className="w-64 p-1.5">
        <input
          type="search"
          value={text}
          onChange={(e) => search(e.target.value)}
          placeholder="Search…"
          aria-label={`Search ${label.toLowerCase()}`}
          className="w-full mb-1 px-2.5 py-1.5 text-xs bg-card border border-border rounded-md text-text-primary placeholder:text-text-muted outline-none focus:border-primary/50"
        />
        <div className="max-h-56 overflow-y-auto">
          {[{ value: "", label: anyLabel }, ...shown].map((option) => (
            <button
              key={option.value}
              type="button"
              aria-pressed={option.value === value}
              onClick={() => pick(option.value)}
              className="w-full flex items-center justify-between gap-2 px-2.5 py-1.5 text-xs text-left text-text-secondary rounded-md hover:bg-hover-medium"
            >
              <span className="truncate">{option.label}</span>
              {option.value === value && (
                <CheckIcon
                  className="w-3.5 h-3.5 shrink-0 text-primary"
                  strokeWidth={2.5}
                />
              )}
            </button>
          ))}
        </div>
      </Dropdown.Panel>
    </Dropdown>
  );
}

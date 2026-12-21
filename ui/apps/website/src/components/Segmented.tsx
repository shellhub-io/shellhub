import { cn } from "@shellhub/design-system/cn";
import { useRef, type KeyboardEvent } from "react";

/**
 * Props of Segmented. label names the group for assistive technology, since the options alone
 * do not say what they choose between.
 */
export interface SegmentedProps<T extends string> {
  label: string;
  options: readonly { value: T; label: string }[];
  value: T;
  onChange: (value: T) => void;
}

/**
 * A row of mutually exclusive options drawn as a pill, the radio group pattern: only the chosen
 * option is in the tab order, and the arrow keys, Home and End move the choice and the focus
 * together, wrapping at the ends.
 */
export function Segmented<T extends string>({
  label,
  options,
  value,
  onChange,
}: SegmentedProps<T>) {
  const buttons = useRef<(HTMLButtonElement | null)[]>([]);

  const choose = (index: number) => {
    const next = (index + options.length) % options.length;
    onChange(options[next].value);
    buttons.current[next]?.focus();
  };

  const onKeyDown = (event: KeyboardEvent, index: number) => {
    const moves: Record<string, number> = {
      ArrowRight: index + 1,
      ArrowDown: index + 1,
      ArrowLeft: index - 1,
      ArrowUp: index - 1,
      Home: 0,
      End: options.length - 1,
    };
    if (!(event.key in moves)) return;
    event.preventDefault();
    choose(moves[event.key]);
  };

  return (
    <div
      role="radiogroup"
      aria-label={label}
      className="flex rounded-full border border-border bg-background p-0.5 font-mono text-[11px]"
    >
      {options.map((option, i) => {
        const checked = option.value === value;
        return (
          <button
            key={option.value}
            ref={(el) => {
              buttons.current[i] = el;
            }}
            type="button"
            // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- the option builds the radio keyboard model by hand (roving tabIndex, arrow keys), so a native radio means rewriting that, not swapping a tag
            role="radio"
            aria-checked={checked}
            tabIndex={checked ? 0 : -1}
            onClick={() => onChange(option.value)}
            onKeyDown={(e) => onKeyDown(e, i)}
            className={cn(
              "rounded-full px-3 py-1 transition-colors",
              checked
                ? "bg-primary/20 text-text-primary"
                : "text-text-muted hover:text-text-secondary",
            )}
          >
            {option.label}
          </button>
        );
      })}
    </div>
  );
}

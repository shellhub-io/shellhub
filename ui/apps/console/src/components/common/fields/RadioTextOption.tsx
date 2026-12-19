import { cn } from "@shellhub/design-system/cn";
import { ReactNode } from "react";
import { useRadioGroupContext } from "@/components/common/fields/radioGroupContext";

const variantClasses = {
  pill: {
    base: "inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium rounded-md border cursor-pointer transition-all focus-within:ring-2 focus-within:ring-primary/40",
    selected:
      "bg-primary/[0.08] border-primary/30 text-primary ring-1 ring-primary/10",
    idle: "bg-card border-border text-text-secondary hover:border-border-light",
  },
  segment: {
    base: "flex-1 flex items-center justify-center gap-1.5 px-3 py-1.5 rounded-md text-xs font-medium cursor-pointer transition-all focus-within:ring-2 focus-within:ring-primary/40",
    selected: "bg-primary/10 text-primary border border-primary/20",
    idle: "text-text-secondary hover:text-text-primary border border-transparent",
  },
};

/**
 * RadioTextOption renders one option of a RadioGroupField as a short text label with an optional
 * icon. The variant picks the look: a standalone pill or a segment of a joined control. It reads
 * the group from context, so it only works inside one.
 */
export default function RadioTextOption<T extends string>({
  variant,
  value,
  label,
  icon,
}: {
  variant: keyof typeof variantClasses;
  value: T;
  label: string;
  icon?: ReactNode;
}) {
  const { name, value: groupValue, onChange } = useRadioGroupContext();
  const selected = groupValue === value;
  const classes = variantClasses[variant];

  return (
    <label
      className={cn(classes.base, selected ? classes.selected : classes.idle)}
    >
      <input
        type="radio"
        name={name}
        value={value}
        checked={selected}
        onChange={() => onChange(value)}
        className="sr-only"
      />
      {icon}
      {label}
    </label>
  );
}

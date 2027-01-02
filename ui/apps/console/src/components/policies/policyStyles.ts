import { cn } from "@shellhub/design-system/cn";

/**
 * The class of a tab inside a PickerBox panel, on when its options are the ones showing.
 */
export const pickerTabClass = (on: boolean) =>
  cn(
    "px-2.5 py-1.5 text-xs rounded-md border font-medium transition-colors",
    on
      ? "bg-primary/12 text-primary border-primary/30"
      : "bg-transparent text-text-secondary border-transparent hover:text-text-primary",
  );

/**
 * Sizes an icon to the text of a PolicyChip and keeps it from shrinking beside a long one.
 */
export const CHIP_ICON = "w-3 h-3 shrink-0";

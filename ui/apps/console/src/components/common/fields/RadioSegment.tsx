import { ReactNode } from "react";
import RadioTextOption from "@/components/common/fields/RadioTextOption";

/**
 * One option of a RadioGroupField, drawn as a segment of a joined control. For a set of two or
 * three that read as one switch.
 */
export default function RadioSegment<T extends string>({
  value,
  label,
  icon,
}: {
  value: T;
  label: string;
  icon?: ReactNode;
}) {
  return (
    <RadioTextOption
      variant="segment"
      value={value}
      label={label}
      icon={icon}
    />
  );
}

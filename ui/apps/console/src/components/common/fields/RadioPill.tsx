import { ReactNode } from "react";
import RadioTextOption from "@/components/common/fields/RadioTextOption";

/**
 * One option of a RadioGroupField, drawn as a pill. For a short set where the options are a word
 * each.
 */
export default function RadioPill<T extends string>({
  value,
  label,
  icon,
}: {
  value: T;
  label: string;
  icon?: ReactNode;
}) {
  return (
    <RadioTextOption variant="pill" value={value} label={label} icon={icon} />
  );
}

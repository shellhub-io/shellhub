import RadioTextOption from "@/components/common/fields/RadioTextOption";

/**
 * One option of a RadioGroupField, drawn as a pill. For a short set where the options are a word
 * each.
 */
export default function RadioPill<T extends string>({
  value,
  label,
}: {
  value: T;
  label: string;
}) {
  return <RadioTextOption variant="pill" value={value} label={label} />;
}

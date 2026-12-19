import { type ReactNode } from "react";
import {
  useController,
  type Control,
  type FieldValues,
  type Path,
} from "react-hook-form";
import RadioGroupField from "@/components/common/fields/RadioGroupField";

type Props<TFieldValues extends FieldValues> = {
  name: Path<TFieldValues>;
  control: Control<TFieldValues>;
  containerClassName?: string;
  children: ReactNode;
} & (
  | { label: string; labelledBy?: never }
  | { label?: never; labelledBy: string }
);

/**
 * RadioGroupField bound to react-hook-form.
 */
export default function FormRadioGroupField<TFieldValues extends FieldValues>({
  name,
  control,
  containerClassName,
  children,
  ...labelProps
}: Props<TFieldValues>) {
  const {
    field,
    fieldState: { error },
  } = useController({ name, control });

  return (
    <RadioGroupField
      containerClassName={containerClassName}
      value={field.value}
      onChange={field.onChange}
      error={error?.message}
      {...labelProps}
    >
      {children}
    </RadioGroupField>
  );
}

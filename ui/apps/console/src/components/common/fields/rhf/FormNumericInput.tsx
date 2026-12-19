import type { ComponentProps } from "react";
import {
  useController,
  type Control,
  type FieldValues,
  type Path,
} from "react-hook-form";
import NumericInput from "@/components/common/fields/NumericInput";

type NumericInputProps = Omit<
  ComponentProps<typeof NumericInput>,
  "value" | "onChange" | "error"
>;

type Props<T extends FieldValues> = NumericInputProps & {
  name: Path<T>;
  control: Control<T>;
};

/**
 * NumericInput bound to react-hook-form.
 */
export default function FormNumericInput<T extends FieldValues>({
  name,
  control,
  ...rest
}: Props<T>) {
  const {
    field,
    fieldState: { error },
  } = useController({ name, control });

  return (
    <NumericInput
      {...rest}
      value={field.value}
      onChange={field.onChange}
      onBlur={field.onBlur}
      error={error?.message}
    />
  );
}

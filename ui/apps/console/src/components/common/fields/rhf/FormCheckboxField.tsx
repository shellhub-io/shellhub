import type { ComponentProps } from "react";
import {
  useController,
  type Control,
  type FieldValues,
  type Path,
} from "react-hook-form";
import CheckboxField from "@/components/common/fields/CheckboxField";

type CheckboxFieldProps = Omit<
  ComponentProps<typeof CheckboxField>,
  "checked" | "onChange" | "error"
>;

type Props<T extends FieldValues> = CheckboxFieldProps & {
  name: Path<T>;
  control: Control<T>;
};

/**
 * CheckboxField bound to react-hook-form, so the value and its error come from the form rather
 * than from the caller.
 */
export default function FormCheckboxField<T extends FieldValues>({
  name,
  control,
  ...rest
}: Props<T>) {
  const {
    field,
    fieldState: { error },
  } = useController({ name, control });

  return (
    <CheckboxField
      {...rest}
      checked={field.value}
      onChange={field.onChange}
      onBlur={field.onBlur}
      error={error?.message}
    />
  );
}

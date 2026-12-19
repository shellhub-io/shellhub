import type { ComponentProps } from "react";
import {
  useController,
  type Control,
  type FieldValues,
  type Path,
} from "react-hook-form";
import PasswordField from "@/components/common/fields/PasswordField";

type PasswordFieldProps = Omit<
  ComponentProps<typeof PasswordField>,
  "value" | "onChange" | "error"
>;

type Props<T extends FieldValues> = PasswordFieldProps & {
  name: Path<T>;
  control: Control<T>;
  onValueChange?: (value: string) => void;
};

/**
 * PasswordField bound to react-hook-form.
 */
export default function FormPasswordField<T extends FieldValues>({
  name,
  control,
  onValueChange,
  ...rest
}: Props<T>) {
  const {
    field,
    fieldState: { error },
  } = useController({ name, control });

  return (
    <PasswordField
      {...rest}
      value={field.value}
      onChange={(v) => {
        field.onChange(v);
        onValueChange?.(v);
      }}
      onBlur={field.onBlur}
      error={error?.message}
    />
  );
}

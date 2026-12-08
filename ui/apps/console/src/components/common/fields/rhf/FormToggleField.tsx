import {
  useController,
  type Control,
  type FieldValues,
  type Path,
} from "react-hook-form";
import { Toggle } from "@shellhub/design-system/primitives";
import { cn } from "@shellhub/design-system/cn";
import { LABEL } from "@/utils/styles";
import FieldError from "@/components/common/fields/FieldError";

type Props<T extends FieldValues> = {
  name: Path<T>;
  control: Control<T>;
  label: string;
};

/**
 * A toggle bound to react-hook-form.
 */
export default function FormToggleField<T extends FieldValues>({
  name,
  control,
  label,
}: Props<T>) {
  const {
    field,
    fieldState: { error },
  } = useController({ name, control });

  const checked = Boolean(field.value);
  const errorMessage = error?.message;
  const labelId = `${name}-label`;
  const errorId = `${name}-error`;

  return (
    <div>
      <span id={labelId} className={LABEL}>
        {label}
      </span>

      <div
        className={cn(
          "flex items-center gap-2.5 text-sm",
          checked ? "text-primary" : "text-text-muted",
        )}
      >
        <Toggle
          enabled={checked}
          onChange={field.onChange}
          onBlur={field.onBlur}
          aria-labelledby={labelId}
          aria-invalid={errorMessage ? true : undefined}
          aria-describedby={errorMessage ? errorId : undefined}
        />
        {checked ? "Active" : "Inactive"}
      </div>

      <FieldError id={errorId}>{errorMessage}</FieldError>
    </div>
  );
}

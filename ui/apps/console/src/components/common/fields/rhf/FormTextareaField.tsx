import { cn } from "@shellhub/design-system/cn";
import type { TextareaHTMLAttributes } from "react";
import {
  useController,
  type Control,
  type FieldValues,
  type Path,
} from "react-hook-form";
import FieldError from "@/components/common/fields/FieldError";
import FieldLabel from "@/components/common/fields/FieldLabel";
import { INPUT } from "@/utils/styles";

type TextareaProps = Omit<
  TextareaHTMLAttributes<HTMLTextAreaElement>,
  "id" | "value" | "onChange"
>;

type Props<T extends FieldValues> = TextareaProps & {
  id: string;
  label: string;
  name: Path<T>;
  control: Control<T>;
};

/**
 * A multi-line field bound to react-hook-form.
 */
export default function FormTextareaField<T extends FieldValues>({
  id,
  label,
  name,
  control,
  className,
  ...rest
}: Props<T>) {
  const {
    field,
    fieldState: { error },
  } = useController({ name, control });

  const errorMessage = error?.message;
  const errorId = `${id}-error`;

  return (
    <div>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <textarea
        {...rest}
        id={id}
        value={field.value}
        onChange={(e) => field.onChange(e.target.value)}
        onBlur={field.onBlur}
        aria-invalid={errorMessage ? true : undefined}
        aria-describedby={errorMessage ? errorId : undefined}
        className={cn(INPUT, className)}
      />
      <FieldError id={errorId}>{errorMessage}</FieldError>
    </div>
  );
}

import {
  useController,
  type Control,
  type FieldValues,
  type Path,
} from "react-hook-form";
import type { ComponentProps } from "react";
import TagsSelector from "@/components/common/fields/TagsSelector";

type TagsSelectorProps = Omit<
  ComponentProps<typeof TagsSelector>,
  "selected" | "onChange" | "error"
>;

type Props<T extends FieldValues> = TagsSelectorProps & {
  name: Path<T>;
  control: Control<T>;
};

/**
 * TagsSelector bound to react-hook-form.
 */
export default function FormTagsSelector<T extends FieldValues>({
  name,
  control,
  ...rest
}: Props<T>) {
  const {
    field,
    fieldState: { error },
  } = useController({ name, control });

  return (
    <TagsSelector
      {...rest}
      selected={field.value ?? []}
      onChange={field.onChange}
      error={error?.message}
    />
  );
}

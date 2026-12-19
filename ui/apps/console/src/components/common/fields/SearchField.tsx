import { useId } from "react";
import { MagnifyingGlassIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import InputField from "@/components/common/fields/InputField";

interface SearchFieldProps {
  value: string;
  onChange: (next: string) => void;
  placeholder: string;
  "aria-label": string;
  className?: string;
  full?: boolean;
  toolbar?: boolean;
  maxLength?: number;
}

/**
 * The search box above a list, with its clear button. It is monospaced and as tall as a form field;
 * toolbar renders it in the regular font at the 36px height of the toolbar controls beside it.
 * maxLength caps what can be typed or pasted, not a value that arrives through the URL.
 */
export default function SearchField({
  value,
  onChange,
  placeholder,
  "aria-label": ariaLabel,
  className,
  full = false,
  toolbar = false,
  maxLength,
}: SearchFieldProps) {
  const inputId = useId();

  const wrapperClasses = cn(!full && "max-w-sm w-full", className);

  return (
    <div className={wrapperClasses || undefined}>
      <InputField
        id={inputId}
        label={ariaLabel}
        hideLabel
        variant={toolbar ? "default" : "mono"}
        className={toolbar ? "h-9 py-0 text-xs rounded-md" : undefined}
        type="search"
        value={value}
        onChange={onChange}
        placeholder={placeholder}
        maxLength={maxLength}
        prependIcon={
          <MagnifyingGlassIcon
            aria-hidden="true"
            className="w-4 h-4 text-text-muted"
            strokeWidth={2}
          />
        }
      />
    </div>
  );
}

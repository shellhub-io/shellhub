import { MagnifyingGlassIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { useId } from "react";
import InputField from "@/components/common/fields/InputField";
import { useFriendly } from "@/stores/interfaceStore";

interface SearchFieldProps {
  value: string;
  onChange: (next: string) => void;
  placeholder: string;
  "aria-label": string;
  className?: string;
  full?: boolean;
  toolbar?: boolean;
}

/**
 * The search box above a list, with its clear button. It is monospaced and as tall as a form field;
 * toolbar renders it in the regular font at the 36px height of the toolbar controls beside it. The
 * friendly interface draws both alike, in the regular font and taller.
 */
export default function SearchField({
  value,
  onChange,
  placeholder,
  "aria-label": ariaLabel,
  className,
  full = false,
  toolbar = false,
}: SearchFieldProps) {
  const inputId = useId();
  const friendly = useFriendly();

  const wrapperClasses = cn(!full && "max-w-sm w-full", className);

  return (
    <div className={wrapperClasses || undefined}>
      <InputField
        id={inputId}
        label={ariaLabel}
        hideLabel
        variant={toolbar || friendly ? "default" : "mono"}
        className={
          friendly
            ? "h-11 rounded-lg py-0"
            : toolbar
              ? "h-9 py-0 text-xs rounded-md"
              : undefined
        }
        type="search"
        value={value}
        onChange={onChange}
        placeholder={placeholder}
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

import { cn } from "@shellhub/design-system/cn";
import { type ReactNode, useId } from "react";
import CopyButton from "@/components/common/CopyButton";
import { LABEL_BASE } from "@/utils/styles";

interface InfoItemProps {
  label: string;
  value?: string;
  mono?: boolean;
  copyable?: boolean;
  truncate?: number;
  children?: ReactNode;
}

/**
 * A labelled value in a detail panel. mono is for anything a user may compare character by
 * character, such as a hash or an address. Children replace the value; a muted dash stands in when
 * neither gives anything to show.
 */
export default function InfoItem({
  label,
  value,
  mono,
  copyable,
  truncate,
  children,
}: InfoItemProps) {
  const labelId = useId();
  const display = truncate && value ? value.slice(0, truncate) : value;

  return (
    <div>
      <dt id={labelId} className={LABEL_BASE}>
        {label}
      </dt>
      <dd aria-labelledby={labelId} className="flex items-center gap-1 mt-0.5">
        {children ||
          (display ? (
            <>
              <span
                data-code={mono || undefined}
                className={cn(
                  "text-sm text-text-primary",
                  mono ? "font-mono text-xs" : "font-medium",
                )}
              >
                {display}
              </span>
              {copyable && value && <CopyButton text={value} />}
            </>
          ) : (
            <span className="text-sm text-text-muted">—</span>
          ))}
      </dd>
    </div>
  );
}

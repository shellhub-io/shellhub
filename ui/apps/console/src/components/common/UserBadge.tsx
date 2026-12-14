import { ReactNode } from "react";
import { getInitials } from "@/utils/string";

/**
 * A monogram plus a name and email, for showing who a row belongs to. It
 * stacks the name over the email, or over secondary when given; with no name,
 * the email takes the name's line.
 */
export default function UserBadge({
  name,
  email,
  trailing,
  secondary,
}: {
  name?: string | null;
  email?: string | null;
  trailing?: ReactNode;
  secondary?: ReactNode;
}) {
  const primary = name || email || "—";
  const secondaryLine = secondary ?? (name && email ? email : undefined);

  return (
    <span className="inline-flex items-center gap-2.5 min-w-0">
      <span className="grid place-items-center w-8 h-8 rounded-lg shrink-0 bg-card border border-border text-2xs font-bold font-mono text-text-muted">
        {getInitials(primary) || "?"}
      </span>
      <span className="flex flex-col min-w-0">
        <span className="flex items-center gap-1.5 text-sm font-medium text-text-primary truncate">
          {primary}
          {trailing}
        </span>
        {secondaryLine && (
          <span className="text-xs text-text-muted truncate">
            {secondaryLine}
          </span>
        )}
      </span>
    </span>
  );
}

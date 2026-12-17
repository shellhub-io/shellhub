import { formatRelative } from "@/utils/date";

interface LastSeenCellProps {
  value?: string;
}

/**
 * A timestamp, such as a last-seen or a start time, as a relative phrase. An absent value renders
 * as an em dash rather than as the epoch.
 */
export default function LastSeenCell({ value }: LastSeenCellProps) {
  return (
    <span className="text-xs text-text-secondary whitespace-nowrap">
      {formatRelative(value)}
    </span>
  );
}

import { isExpired } from "@/pages/team/helpers";
import { formatExpiry } from "@/utils/date";
import Tag from "./Tag";

/**
 * When a key expires, in a list, with a tag under the date once it has. at is in Unix seconds, and
 * zero or less never expires.
 */
export default function Expiry({ at }: { at: number }) {
  return (
    <span className="inline-flex flex-col items-start gap-1 text-text-secondary">
      <span className="whitespace-nowrap">{formatExpiry(at)}</span>
      {isExpired(at) && <Tag tone="urgent">Expired</Tag>}
    </span>
  );
}

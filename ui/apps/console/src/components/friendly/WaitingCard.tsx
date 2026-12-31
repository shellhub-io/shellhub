import { ClockIcon } from "@heroicons/react/24/outline";
import { Link } from "react-router-dom";

/**
 * Says how many devices wait for approval, with the way to decide on them. Renders nothing for none.
 */
export default function WaitingCard({ count }: { count: number }) {
  if (count === 0) return null;

  return (
    <div className="friendly-need mt-6">
      <ClockIcon className="h-6 w-6 shrink-0" aria-hidden="true" />
      <p className="min-w-0 flex-1 font-semibold text-text-primary">
        {count === 1
          ? "A device is waiting for your approval"
          : `${count} devices are waiting for your approval`}
      </p>
      <Link to="/devices/pending" className="friendly-button" data-tone="go">
        Review
      </Link>
    </div>
  );
}

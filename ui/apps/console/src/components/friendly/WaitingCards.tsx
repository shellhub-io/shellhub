import { ClockIcon } from "@heroicons/react/24/outline";
import { Link } from "react-router-dom";
import type { Waiting } from "./useWaitingDevices";

/**
 * A card for each entry of useWaitingDevices, leading to where its devices are accepted or
 * rejected. Renders nothing when none waits.
 */
export default function WaitingCards({ waiting }: { waiting: Waiting[] }) {
  if (waiting.length === 0) return null;

  return (
    <div className="mt-6 grid gap-2.5">
      {waiting.map(({ id, count, through, link }) => (
        <div key={id} className="friendly-need">
          <ClockIcon className="h-6 w-6 shrink-0" aria-hidden="true" />
          <div className="min-w-0 flex-1">
            <p className="font-semibold text-text-primary">
              {count === 1
                ? "A device wants to join"
                : `${count} devices want to join`}
            </p>
            {through && (
              <p className="truncate text-sm text-text-secondary">
                Through {through}
              </p>
            )}
          </div>
          <Link {...link} className="friendly-button" data-tone="go">
            Review
          </Link>
        </div>
      ))}
    </div>
  );
}

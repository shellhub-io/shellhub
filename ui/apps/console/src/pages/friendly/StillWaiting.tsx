import { Link } from "react-router-dom";
import type { ProvisioningKey } from "@/client";
import { provisioningKeyActivityPath } from "@/pages/provisioning-keys/helpers";
import type { LeftWaiting } from "./AcceptManyDialog";

interface Group {
  reason: string;
  exhaustedKey?: string;
  names: string[];
}

function grouped(left: LeftWaiting[]): Group[] {
  const groups = new Map<string, Group>();
  for (const { device, reason, exhaustedKey } of left) {
    const id = `${reason}:${exhaustedKey ?? ""}`;
    const group = groups.get(id) ?? { reason, exhaustedKey, names: [] };
    group.names.push(device.name);
    groups.set(id, group);
  }
  return [...groups.values()];
}

/**
 * The devices that accepting many left waiting, together by reason. For the ones whose provisioning
 * key reached its limit it leads to the key, where the limit is raised. Renders nothing when none
 * was left.
 */
export default function StillWaiting({
  left,
  provisioningKeys,
  onDismiss,
}: {
  left: LeftWaiting[];
  provisioningKeys: ProvisioningKey[];
  onDismiss: () => void;
}) {
  if (left.length === 0) return null;

  return (
    <div role="alert" className="friendly-need mb-4 !items-start">
      <div className="min-w-0 flex-1">
        <p className="font-semibold text-text-primary">
          {left.length === 1
            ? "1 device is still waiting"
            : `${left.length} devices are still waiting`}
        </p>
        <ul className="mt-1 grid gap-2">
          {grouped(left).map(({ reason, exhaustedKey, names }) => {
            const key = provisioningKeys.find(({ id }) => id === exhaustedKey);
            return (
              <li key={`${reason}:${exhaustedKey ?? ""}`}>
                <p className="text-text-primary">
                  {reason}{" "}
                  {key && (
                    <Link
                      to={provisioningKeyActivityPath(key.id)}
                      className="friendly-link"
                    >
                      Raise the limit of {key.name}
                    </Link>
                  )}
                </p>
                <p className="max-h-24 overflow-y-auto text-sm text-text-secondary">
                  {names.join(", ")}
                </p>
              </li>
            );
          })}
        </ul>
      </div>
      <button type="button" className="friendly-link" onClick={onDismiss}>
        Dismiss
      </button>
    </div>
  );
}

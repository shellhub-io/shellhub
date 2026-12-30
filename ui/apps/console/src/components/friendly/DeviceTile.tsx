import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import DistroIcon from "@/components/common/DistroIcon";
import RestrictedAction from "@/components/common/RestrictedAction";
import type { NormalizedDevice } from "@/hooks/useDevices";
import { useTerminalStore } from "@/stores/terminalStore";
import { presence } from "./words";

/**
 * A device or container as a tile: the whole tile leads to its page, to unless given being the
 * device's, and Connect opens a terminal in place. action takes the place of Connect, for one that
 * waits for a decision.
 */
export default function DeviceTile({
  device,
  to = `/devices/${device.uid}`,
  action,
}: {
  device: NormalizedDevice;
  to?: string;
  action?: ReactNode;
}) {
  const connect = useTerminalStore((s) => s.connect);

  return (
    <li className="friendly-tile">
      <div className="flex items-start gap-3">
        <DistroIcon
          id={device.info?.id ?? ""}
          className="mt-0.5 text-2xl leading-none text-text-secondary"
        />
        <div className="min-w-0 flex-1">
          <Link
            to={to}
            title={device.name}
            className="block truncate font-semibold text-text-primary after:absolute after:inset-0 after:rounded-[18px]"
          >
            {device.name}
          </Link>
          <p className="truncate text-sm text-text-secondary">
            {device.info?.pretty_name ?? "Unknown system"}
          </p>
        </div>
      </div>
      {device.tags.length > 0 && (
        <p className="truncate text-sm text-text-muted">
          {device.tags.map((tag) => `#${tag}`).join(" ")}
        </p>
      )}
      <div className="mt-auto flex min-h-10 items-center gap-1.5">
        <span
          className="friendly-dot"
          data-state={device.online ? "on" : "off"}
        />
        <span className="min-w-0 flex-1 text-sm text-text-secondary">
          {presence(device)}
        </span>
        {action && <span className="relative">{action}</span>}
        {!action && device.online && (
          <span className="relative">
            <RestrictedAction permission="DeviceConnect">
              <button
                type="button"
                className="friendly-button"
                data-tone="sheet"
                aria-label={`Connect to ${device.name}`}
                onClick={() => connect(device.uid, device.name)}
              >
                Connect
              </button>
            </RestrictedAction>
          </span>
        )}
      </div>
    </li>
  );
}

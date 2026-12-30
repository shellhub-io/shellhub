import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import type { Device } from "@/client";
import DistroIcon from "@/components/common/DistroIcon";
import RestrictedAction from "@/components/common/RestrictedAction";
import { useDevice } from "@/hooks/useDeviceRequests";
import { useTerminalStore } from "@/stores/terminalStore";
import type { useArrivals } from "./useArrivals";

const ONLINE_POLL_MS = 3000;

type Newcomer = Pick<Device, "uid" | "name" | "online" | "info">;

function Arrival({
  device,
  state,
  detail,
  children,
}: {
  device: Newcomer;
  state: "on" | "wait";
  detail: string;
  children: ReactNode;
}) {
  return (
    <li className="flex flex-wrap items-center gap-3 py-3">
      <span className="flex size-12 shrink-0 items-center justify-center rounded-[16px] bg-surface text-3xl leading-none">
        <DistroIcon id={device.info?.id ?? ""} />
      </span>
      <div className="min-w-0 flex-1 basis-48">
        <p className="truncate text-lg font-semibold text-text-primary">
          {device.name}
        </p>
        <p className="flex items-center gap-1.5 text-text-secondary">
          <span className="friendly-dot !mx-0" data-state={state} />
          {[detail, device.info?.pretty_name].filter(Boolean).join(" · ")}
        </p>
      </div>
      <div className="flex items-center gap-2">{children}</div>
    </li>
  );
}

function Joined({ device }: { device: Newcomer }) {
  const connect = useTerminalStore((s) => s.connect);

  return (
    <Arrival
      device={device}
      state={device.online ? "on" : "wait"}
      detail={device.online ? "Online" : "Connecting…"}
    >
      <RestrictedAction permission="DeviceConnect">
        <button
          type="button"
          className="friendly-button"
          data-tone="go"
          disabled={!device.online}
          aria-label={`Connect to ${device.name}`}
          onClick={() => connect(device.uid, device.name)}
        >
          Connect
        </button>
      </RestrictedAction>
      <Link
        to={`/devices/${device.uid}`}
        className="friendly-button"
        data-tone="sheet"
      >
        Details
      </Link>
    </Arrival>
  );
}

function JoinedByUid({ uid }: { uid: string }) {
  const { device } = useDevice(uid, {
    refetchInterval: (current) => (current?.online ? false : ONLINE_POLL_MS),
  });

  return device && <Joined device={device} />;
}

/**
 * The devices that registered while the page was open, one row each: a review for one that needs
 * approval, and Connect for one that joined, once it is online. Renders nothing before the first. unseen
 * are the uids of devices known to have joined that joined does not hold, such as one that took the
 * place of an older device and so is not new.
 */
export default function Arrivals({
  joined,
  waiting,
  unseen = [],
}: Pick<ReturnType<typeof useArrivals>, "joined" | "waiting"> & {
  unseen?: string[];
}) {
  if (joined.length + waiting.length + unseen.length === 0) return null;

  return (
    <ul className="friendly-rows rounded-xl bg-card px-4">
      {waiting.map((device) => (
        <Arrival
          key={device.uid}
          device={device}
          state="wait"
          detail="Waiting for your approval"
        >
          <Link
            to={`/devices/${device.uid}`}
            className="friendly-button"
            data-tone="go"
          >
            Review
          </Link>
        </Arrival>
      ))}
      {joined.map((device) => (
        <Joined key={device.uid} device={device} />
      ))}
      {unseen.map((uid) => (
        <JoinedByUid key={uid} uid={uid} />
      ))}
    </ul>
  );
}

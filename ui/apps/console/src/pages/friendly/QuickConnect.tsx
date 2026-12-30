import { ArrowUpIcon } from "@heroicons/react/24/outline";
import { useState, type SubmitEvent } from "react";
import { useNavigate } from "react-router-dom";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { useDevices, type NormalizedDevice } from "@/hooks/useDevices";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useAuthStore } from "@/stores/authStore";
import { useRecentDevicesStore } from "@/stores/recentDevicesStore";
import { useTerminalStore } from "@/stores/terminalStore";

const MATCHES_SHOWN = 5;
const RECENTS_SHOWN = 4;

/**
 * The box that opens a terminal by device name. Matches show as one types; picking one, or Enter
 * for the first online, connects to it. An offline device, or any for a member who may not
 * connect, opens its page instead. Enter does nothing while the matches still answer an earlier
 * text. While the box is empty it offers the devices this browser connected to last.
 */
export default function QuickConnect() {
  const navigate = useNavigate();
  const [text, setText] = useState("");
  const search = text.trim();
  const settled = useDebouncedValue(search);
  const canConnect = useHasPermission("DeviceConnect");
  const connect = useTerminalStore((s) => s.connect);
  const tenant = useAuthStore((s) => s.tenant) ?? "";
  const recents = useRecentDevicesStore((s) => s.byTenant[tenant]);
  const { devices, isLoading, error } = useDevices({
    status: "accepted",
    search: settled,
    perPage: MATCHES_SHOWN,
    enabled: settled !== "",
  });
  const ready = search !== "" && settled === search && !isLoading;
  const matches = search === "" ? [] : devices;

  const pick = (device: Pick<NormalizedDevice, "uid" | "name" | "online">) => {
    if (device.online && canConnect) connect(device.uid, device.name);
    else void navigate(`/devices/${device.uid}`);
  };

  const submit = (event: SubmitEvent) => {
    event.preventDefault();
    if (!ready) return;
    const target = matches.find((device) => device.online) ?? matches[0];
    if (target) pick(target);
  };

  return (
    <div className="mt-7">
      <form className="friendly-ask" onSubmit={submit}>
        <input
          type="text"
          value={text}
          maxLength={255}
          onChange={(event) => setText(event.target.value)}
          aria-label="Open a device by name"
          placeholder="Which device do you want to open?"
          autoComplete="off"
          className="min-w-0 flex-1 bg-transparent py-2 text-lg text-text-primary outline-none placeholder:text-text-muted"
        />
        <button
          type="submit"
          aria-label="Open"
          disabled={!ready || matches.length === 0}
          className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[14px] bg-[rgb(var(--f-go))] text-[rgb(var(--f-go-ink))] disabled:opacity-50"
        >
          <ArrowUpIcon className="h-5 w-5" strokeWidth={2.4} />
        </button>
      </form>

      {matches.length > 0 && (
        <ul className="friendly-rows mt-2 px-1">
          {matches.map((device) => (
            <li key={device.uid}>
              <button
                type="button"
                onClick={() => pick(device)}
                className="group flex w-full items-center gap-3 py-2.5 text-left"
              >
                <span
                  className="friendly-dot"
                  data-state={device.online ? "on" : "off"}
                />
                <span className="min-w-0 flex-1 truncate font-semibold text-text-primary group-hover:underline">
                  {device.name}
                </span>
                <span className="text-sm text-text-secondary">
                  {device.online && canConnect
                    ? "Connect"
                    : device.online
                      ? "See device"
                      : "Offline"}
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
      {ready && matches.length === 0 && (
        <p
          // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- an <output> is not reliably announced as a live region, so the status role stays
          role="status"
          className="mt-3 px-1 text-text-secondary"
        >
          {error
            ? "Could not search your devices. Try again."
            : `No device is called “${search}”.`}
        </p>
      )}

      {search === "" && canConnect && recents && recents.length > 0 && (
        <div className="mt-3 flex flex-wrap items-center gap-2">
          <span className="text-sm text-text-muted">Open again</span>
          {recents.slice(0, RECENTS_SHOWN).map(({ uid, name }) => (
            <button
              key={uid}
              type="button"
              aria-label={`Connect to ${name}`}
              onClick={() => connect(uid, name)}
              className="max-w-full truncate rounded-full bg-card px-4 py-1.5 text-sm text-text-secondary hover:text-text-primary"
            >
              {name}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

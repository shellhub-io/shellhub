import { ArrowUpIcon } from "@heroicons/react/24/outline";
import { useState, type SubmitEvent } from "react";
import { useNavigate } from "react-router-dom";
import KeptTerminal from "@/components/friendly/KeptTerminal";
import { useActiveTerminals } from "@/components/friendly/useActiveTerminals";
import { presence, WINDOW_DOT } from "@/components/friendly/words";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { useDevices } from "@/hooks/useDevices";
import { useWorkspaceTabs } from "@/hooks/useWorkspaceTabs";
import { useCommandPaletteStore } from "@/stores/commandPaletteStore";

const MATCHES_SHOWN = 5;

const CHIP =
  "flex max-w-full items-center gap-1 rounded-full bg-card py-1.5 pl-2 pr-4 text-sm text-text-secondary hover:text-text-primary";

function ActiveTerminals() {
  const { showTerminal } = useWorkspaceTabs();
  const showAll = useCommandPaletteStore((s) => s.show);
  const { open, kept, more } = useActiveTerminals();

  if (open.length + kept.length + more === 0) return null;

  return (
    <div className="mt-3 flex flex-wrap items-center gap-2">
      <span className="text-sm text-text-muted">Active terminals</span>
      {open.map(({ session, label }) => (
        <button
          key={session.id}
          type="button"
          aria-label={`Back to the terminal on ${session.deviceName} as ${session.username}`}
          onClick={() => void showTerminal(session)}
          className={CHIP}
        >
          <span
            className="friendly-dot"
            data-state={WINDOW_DOT[session.connectionStatus]}
          />
          <span className="truncate">{label}</span>
        </button>
      ))}
      {kept.map(({ terminal, label }) => (
        <KeptTerminal key={terminal.session} terminal={terminal}>
          {(comeBack, whereabouts) => (
            <button
              type="button"
              aria-label={`Back to the terminal on ${terminal.device_name} as ${terminal.username}`}
              title={whereabouts}
              onClick={comeBack}
              className={CHIP}
            >
              <span
                className="friendly-dot"
                data-state={terminal.attached ? "on" : "off"}
              />
              <span className="truncate">{label}</span>
            </button>
          )}
        </KeptTerminal>
      ))}
      {more > 0 && (
        <button
          type="button"
          onClick={() => showAll("resume")}
          className="friendly-link px-1 text-sm"
        >
          {more} more
        </button>
      )}
    </div>
  );
}

/**
 * The box that finds a device by name and opens its page. Matches show as one types; Enter opens the
 * first, and does nothing while the matches still answer an earlier text. While the box is empty the
 * user's active terminals are under it, the same ones the sidebar lists, to go back to.
 */
export default function FindDevice() {
  const navigate = useNavigate();
  const [text, setText] = useState("");
  const search = text.trim();
  const settled = useDebouncedValue(search);
  const { devices, isLoading, error } = useDevices({
    status: "accepted",
    search: settled,
    perPage: MATCHES_SHOWN,
    enabled: settled !== "",
  });
  const ready = search !== "" && settled === search && !isLoading;
  const matches = search === "" ? [] : devices;

  const pick = (uid: string) => void navigate(`/devices/${uid}`);

  const submit = (event: SubmitEvent) => {
    event.preventDefault();
    if (!ready) return;
    if (matches[0]) pick(matches[0].uid);
  };

  return (
    <div className="mt-7">
      <form className="friendly-ask" onSubmit={submit}>
        <input
          type="text"
          value={text}
          maxLength={255}
          onChange={(event) => setText(event.target.value)}
          aria-label="Find a device by name"
          placeholder="Which device are you looking for?"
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
                onClick={() => pick(device.uid)}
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
                  {presence(device)}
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

      {search === "" && <ActiveTerminals />}
    </div>
  );
}

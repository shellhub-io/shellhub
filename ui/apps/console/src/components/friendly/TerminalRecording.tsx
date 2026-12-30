import { ArrowDownTrayIcon, TrashIcon } from "@heroicons/react/24/outline";
import { PlayIcon } from "@heroicons/react/24/solid";
import { Spinner } from "@shellhub/design-system/primitives";
import { useState, type CSSProperties } from "react";
import type { Session } from "@/client";
import RestrictedAction from "@/components/common/RestrictedAction";
import DeleteRecordingDialog from "@/components/sessions/DeleteRecordingDialog";
import { useRecordingPermissions } from "@/hooks/useRecordingPermissions";
import { useSessionRecording } from "@/hooks/useSessionRecording";
import { ansiColor, useTerminalThemeStore } from "@/stores/terminalThemeStore";
import { recordingId } from "@/utils/recordings";
import { sessionDeviceName } from "@/utils/session";
import type { StoryStep } from "./sessionStory";

const CHIP =
  "bg-[color-mix(in_srgb,var(--cast-ink)_18%,var(--cast-paper))] text-[var(--cast-ink)]";
const ICON = `flex size-7 items-center justify-center rounded-md transition-colors hover:bg-[var(--cast-ink)] hover:text-[var(--cast-paper)] disabled:cursor-not-allowed disabled:opacity-60 ${CHIP}`;
const OUTPUT = ["w-3/4", "w-1/2", "w-2/3"];

function Thumbnail({
  session,
  length,
  loading,
}: {
  session: Session;
  length?: string;
  loading: boolean;
}) {
  return (
    <span
      aria-hidden="true"
      data-code
      className="relative flex aspect-video w-52 bg-[var(--cast-paper)] text-[var(--cast-ink)] flex-col gap-1.5 overflow-hidden rounded-xl border border-border p-3 text-left font-mono text-3xs"
    >
      <span className="truncate">
        <span className="text-[var(--cast-user)]">
          {session.username}@{sessionDeviceName(session)}
        </span>
        :~$
      </span>
      {OUTPUT.map((width) => (
        <span
          key={width}
          className={`h-1 rounded-full bg-current opacity-30 ${width}`}
        />
      ))}
      <span className="absolute inset-0 flex items-center justify-center">
        <span className="flex size-11 items-center justify-center rounded-full bg-[var(--cast-ink)] text-[var(--cast-paper)] shadow-lg transition-transform group-enabled:group-hover:scale-110">
          {loading ? (
            <Spinner
              size="sm"
              className="!border-current !border-t-transparent"
            />
          ) : (
            <PlayIcon className="ml-0.5 size-6" />
          )}
        </span>
      </span>
      {length && (
        <span
          className={`absolute bottom-2 right-2 rounded-md px-1.5 py-0.5 font-sans text-xs font-semibold ${CHIP}`}
        >
          {length}
        </span>
      )}
    </span>
  );
}

function watchLabel(
  { length }: NonNullable<StoryStep["terminal"]>,
  active: boolean,
): string {
  if (active) return "Ready when the session ends";
  if (length) return `Watch the ${length}`;
  return "Watch the recording";
}

/**
 * The recording of one terminal of a session, to watch, download or delete. Its thumbnail is a
 * drawing made of the session's login and device in the colours of the user's terminal, with bars for
 * the output, since the recording is only read once it is played, and its length in the corner. It draws nothing for a terminal without a recording; the browser's
 * own copy is only ever of seat zero.
 */
export default function TerminalRecording({
  session,
  terminal,
}: {
  session: Session;
  terminal: NonNullable<StoryStep["terminal"]>;
}) {
  const { seat } = terminal;
  const { available, read, remove } = useRecordingPermissions(
    session.uid,
    session.recorded,
    seat,
  );
  const { isLoading, isDownloading, error, deleted, play, download } =
    useSessionRecording();
  const colors = useTerminalThemeStore((s) => s.theme.colors);
  const [confirming, setConfirming] = useState(false);
  const [removed, setRemoved] = useState(false);

  if (!available || (!session.recorded && seat !== 0)) return null;
  if (removed || deleted.includes(recordingId(session.uid, seat)))
    return (
      <p className="text-sm text-text-muted">Its recording was deleted.</p>
    );

  const ink = {
    "--cast-paper": colors.background,
    "--cast-ink": colors.foreground,
    "--cast-user": ansiColor(colors, "green"),
    "--cast-alarm": ansiColor(colors, "red"),
  } as CSSProperties;
  const label = watchLabel(terminal, session.active);
  const suffix = terminal.number ? `, terminal ${terminal.number}` : "";
  return (
    <div className="mt-2">
      <div className="relative w-fit" style={ink}>
        <RestrictedAction permission={read}>
          <button
            type="button"
            aria-label={`${label}${suffix}`}
            className="group shrink-0 rounded-xl disabled:cursor-not-allowed disabled:opacity-60"
            disabled={session.active || isLoading}
            onClick={() => void play(session, seat)}
          >
            <Thumbnail
              session={session}
              length={session.active ? undefined : terminal.length}
              loading={isLoading}
            />
          </button>
        </RestrictedAction>
        <div className="absolute bottom-2 left-2 flex gap-1">
          {!session.active && (
            <RestrictedAction permission={read}>
              <button
                type="button"
                className={ICON}
                title="Download recording"
                aria-label={`Download recording${suffix}`}
                disabled={isDownloading}
                onClick={() => void download(session, seat)}
              >
                <ArrowDownTrayIcon className="size-4" />
              </button>
            </RestrictedAction>
          )}
          {!(session.active && session.recorded) && (
            <RestrictedAction permission={remove}>
              <button
                type="button"
                className={`${ICON} hover:!bg-[var(--cast-alarm)] hover:!text-[var(--cast-paper)]`}
                title="Delete recording"
                aria-label={`Delete recording${suffix}`}
                onClick={() => setConfirming(true)}
              >
                <TrashIcon className="size-4" />
              </button>
            </RestrictedAction>
          )}
        </div>
      </div>
      {session.active && (
        <p className="mt-1 text-sm text-text-muted">{label}</p>
      )}
      {error && (
        <p role="alert" className="mt-1 text-sm text-accent-red">
          {error}
        </p>
      )}
      <DeleteRecordingDialog
        open={confirming}
        onClose={() => setConfirming(false)}
        sessionUid={session.uid}
        recorded={session.recorded}
        seats={[seat]}
        onDeleted={() => setRemoved(true)}
      />
    </div>
  );
}

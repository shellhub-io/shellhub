import {
  ArrowLeftIcon,
  ArrowRightStartOnRectangleIcon,
  Cog6ToothIcon,
  XMarkIcon,
} from "@heroicons/react/24/outline";
import { useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import TerminalSettingsDrawer from "@/components/terminal/TerminalSettingsDrawer";
import { features } from "@/edition";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import {
  useTerminalStore,
  type RecordingView,
  type TerminalSession,
} from "@/stores/terminalStore";
import { useTerminalThemeStore } from "@/stores/terminalThemeStore";
import { CAST, CAST_BUTTON, castStyle } from "./cast";
import RecMark from "./RecMark";

const ROUND = `flex size-9 shrink-0 items-center justify-center rounded-full ${CAST_BUTTON}`;

function Head({
  title,
  detail,
  recording = false,
  live = false,
  onClose,
}: {
  title: string;
  detail: ReactNode;
  recording?: boolean;
  live?: boolean;
  onClose: () => void;
}) {
  const minimizeAll = useTerminalStore((s) => s.minimizeAll);
  const colors = useTerminalThemeStore((s) => s.theme.colors);
  const leave = live ? "Disconnect" : "Close";
  const Leave = live ? ArrowRightStartOnRectangleIcon : XMarkIcon;
  const [settingsOpen, setSettingsOpen] = useState(false);

  return (
    <header
      style={castStyle(colors)}
      className={`flex shrink-0 items-center gap-3 px-3 pb-1 pt-3 ${CAST}`}
    >
      <button
        type="button"
        onClick={minimizeAll}
        aria-label="Back to the page"
        title="Back to the page. It stays open in the sidebar."
        className={ROUND}
      >
        <ArrowLeftIcon className="size-5" />
      </button>
      <div className="flex min-w-0 flex-1 flex-col sm:flex-row sm:items-baseline sm:gap-2">
        <h2 className="truncate text-lg font-semibold leading-tight">
          {title}
        </h2>
        <p className="truncate text-sm opacity-70 sm:shrink-0">{detail}</p>
      </div>
      {recording && <RecMark label="This session is being recorded" />}
      <button
        type="button"
        aria-label="Terminal settings"
        title="Terminal settings"
        onClick={() => setSettingsOpen(true)}
        className={ROUND}
      >
        <Cog6ToothIcon className="size-5" />
      </button>
      <button
        type="button"
        aria-label={leave}
        title={leave}
        onClick={onClose}
        className={ROUND}
      >
        <Leave className="size-5" />
      </button>
      {createPortal(
        <TerminalSettingsDrawer
          open={settingsOpen}
          onClose={() => setSettingsOpen(false)}
        />,
        document.body,
      )}
    </header>
  );
}

function statusOf({
  connectionStatus,
  sessionUid,
  username,
}: TerminalSession): ReactNode {
  if (connectionStatus === "disconnected")
    return <span className="text-[var(--cast-alarm)]">Disconnected</span>;
  if (connectionStatus === "connected" && sessionUid) return `as ${username}`;
  return (
    <span className="text-[var(--cast-wait)]">Connecting as {username}…</span>
  );
}

const shownSession = (sessions: TerminalSession[]) =>
  sessions.find((s) => s.state === "shown");
const shownRecording = (recordings: RecordingView[]) =>
  recordings.find((r) => r.shown);

/**
 * The top of the terminal or recording in view, drawn as part of it in the terminal's own colours:
 * which it is, as whom, whether it is being recorded, the way back to the page beneath, the terminal
 * settings and Disconnect, which ends a terminal's session, or Close where there is none to end. Renders nothing while the page is what shows.
 */
export default function WindowHead() {
  const session = useTerminalStore((s) => shownSession(s.sessions));
  const recording = useTerminalStore((s) => shownRecording(s.recordings));
  const close = useTerminalStore((s) => s.close);
  const closeRecording = useTerminalStore((s) => s.closeRecording);
  const { namespace } = useCurrentNamespace();
  const namespaceRecords =
    features().paid && namespace?.settings?.session_record === true;

  if (session)
    return (
      <Head
        title={session.deviceName}
        detail={statusOf(session)}
        recording={
          session.connectionStatus !== "disconnected" &&
          (session.record || namespaceRecords)
        }
        live={session.connectionStatus !== "disconnected"}
        onClose={() => close(session.id)}
      />
    );
  if (recording)
    return (
      <Head
        title={recording.title}
        detail="Recording"
        onClose={() => closeRecording(recording.id)}
      />
    );
  return null;
}

import { ArrowLeftIcon, Cog6ToothIcon } from "@heroicons/react/24/outline";
import { useState } from "react";
import { createPortal } from "react-dom";
import TerminalSettingsDrawer from "@/components/terminal/TerminalSettingsDrawer";
import {
  useTerminalStore,
  type ConnectionStatus,
  type RecordingView,
  type TerminalSession,
} from "@/stores/terminalStore";

const STATUS: Record<ConnectionStatus, string> = {
  connected: "Connected",
  connecting: "Connecting…",
  disconnected: "Disconnected",
};

function Head({
  title,
  detail,
  onClose,
}: {
  title: string;
  detail: string;
  onClose: () => void;
}) {
  const minimizeAll = useTerminalStore((s) => s.minimizeAll);
  const [settingsOpen, setSettingsOpen] = useState(false);

  return (
    <header className="flex shrink-0 items-center gap-2 border-b border-border px-3 py-2">
      <button
        type="button"
        onClick={minimizeAll}
        aria-label="Back to the page"
        title="Back to the page. It stays open in the sidebar."
        className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-text-secondary hover:bg-hover-medium"
      >
        <ArrowLeftIcon className="h-5 w-5" />
      </button>
      <div className="min-w-0 flex-1">
        <h2 className="truncate text-lg font-semibold leading-tight text-text-primary">
          {title}
        </h2>
        <p className="truncate text-sm text-text-secondary">{detail}</p>
      </div>
      <button
        type="button"
        aria-label="Terminal settings"
        title="Terminal settings"
        onClick={() => setSettingsOpen(true)}
        className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-text-secondary hover:bg-hover-medium"
      >
        <Cog6ToothIcon className="h-5 w-5" />
      </button>
      <button type="button" onClick={onClose} className="friendly-button">
        Close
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

const shownSession = (sessions: TerminalSession[]) =>
  sessions.find((s) => s.state === "shown");
const shownRecording = (recordings: RecordingView[]) =>
  recordings.find((r) => r.shown);

/**
 * The bar over the terminal or recording in view: which it is, the way back to the page beneath,
 * the terminal settings and Close, which ends a terminal's session. Renders nothing while the page
 * is what shows.
 */
export default function WindowHead() {
  const session = useTerminalStore((s) => shownSession(s.sessions));
  const recording = useTerminalStore((s) => shownRecording(s.recordings));
  const close = useTerminalStore((s) => s.close);
  const closeRecording = useTerminalStore((s) => s.closeRecording);

  if (session)
    return (
      <Head
        title={session.deviceName}
        detail={`${STATUS[session.connectionStatus]} as ${session.username}`}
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

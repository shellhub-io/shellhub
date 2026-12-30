import { PlayIcon } from "@heroicons/react/24/solid";
import { Spinner } from "@shellhub/design-system/primitives";
import { useState } from "react";
import { Link } from "react-router-dom";
import type { Session } from "@/client";
import RestrictedAction from "@/components/common/RestrictedAction";
import { useRecordingPermissions } from "@/hooks/useRecordingPermissions";
import { sessionHasTerminal } from "@/utils/session";
import { sessionLength, sessionSpan } from "./words";

const LINK =
  "relative inline-flex items-center gap-1 font-semibold text-primary hover:underline disabled:cursor-not-allowed disabled:opacity-60 disabled:no-underline";

/**
 * How long a session lasted, told by the one thing to do about it: watch that much of recording, when
 * there is one, or close it while it is open, when the recording is still partial. One that
 * opened several channels leads to its page, which has a card for each terminal. playing says that
 * this session's recording is loading. A session that never got in has no length, and draws nothing.
 */
export default function SessionLength({
  session,
  playing,
  onPlay,
  onClose,
}: {
  session: Session;
  playing: boolean;
  onPlay: () => void;
  onClose: () => Promise<unknown>;
}) {
  const [closing, setClosing] = useState(false);
  const { available, read } = useRecordingPermissions(
    session.uid,
    session.recorded,
  );
  const span = sessionSpan(session);

  const close = async () => {
    setClosing(true);
    try {
      await onClose();
    } finally {
      setClosing(false);
    }
  };

  if (session.active)
    return (
      <span className="whitespace-nowrap">
        {span && `${span} · `}
        <RestrictedAction permission="SessionClose">
          <button
            type="button"
            className={LINK}
            aria-label="Close session"
            disabled={closing}
            onClick={() => void close()}
          >
            Close
          </button>
        </RestrictedAction>
      </span>
    );

  if (!available || !sessionHasTerminal(session)) return span;

  if (session.recorded && (session.events?.seats ?? []).length > 1)
    return (
      <Link
        to={`/sessions/${session.uid}`}
        className={`${LINK} whitespace-nowrap`}
      >
        <PlayIcon className="size-3" />
        Watch the recordings
      </Link>
    );

  return (
    <span className="whitespace-nowrap">
      <RestrictedAction permission={read}>
        <button
          type="button"
          className={LINK}
          disabled={playing}
          onClick={onPlay}
        >
          {playing ? (
            <Spinner size="xs" tone="onSurface" />
          ) : (
            <PlayIcon className="size-3" />
          )}
          Watch the {sessionLength(session)}
        </button>
      </RestrictedAction>
    </span>
  );
}

import type { Session } from "@/client";
import type { usePrincipalName } from "@/hooks/usePrincipalName";
import { formatDateFull, formatDuration } from "@/utils/date";
import { sessionDeviceName } from "@/utils/session";
import Mark from "./Mark";
import { sessionActor } from "./sessionActor";
import SessionAvatar from "./SessionAvatar";
import { sessionDeed, sessionState } from "./words";

/**
 * The heading of a session's page in the friendly interface: what happened as a sentence, and when
 * and for how long under it.
 */
export default function SessionHeadline({
  session,
  principalName,
}: {
  session: Session;
  principalName: ReturnType<typeof usePrincipalName>;
}) {
  const duration = formatDuration(
    session.started_at,
    session.last_seen,
    session.active,
  );

  return (
    <div className="flex min-w-0 items-center gap-4">
      <SessionAvatar session={session} large />
      <div className="min-w-0">
        <h1 className="break-words text-2xl font-semibold leading-tight text-text-primary sm:text-3xl">
          <bdi>{sessionActor(session, principalName)}</bdi>{" "}
          {sessionDeed(session)} <bdi>{sessionDeviceName(session)}</bdi>
        </h1>
        <p className="mt-1.5 flex items-center gap-1.5 text-lg text-text-secondary">
          <Mark state={sessionState(session)} />
          {!session.authenticated
            ? `Did not get in, ${formatDateFull(session.started_at)}`
            : session.active
              ? `Happening now, for ${duration}`
              : `${formatDateFull(session.started_at)}, for ${duration}`}
        </p>
      </div>
    </div>
  );
}

import type { ReactNode } from "react";
import type { Session } from "@/client";
import type { usePrincipalName } from "@/hooks/usePrincipalName";
import { formatDateFull, formatRelative } from "@/utils/date";
import { sessionDeviceName } from "@/utils/session";
import { sessionActor } from "./sessionActor";
import SessionAvatar from "./SessionAvatar";
import SessionThrough from "./SessionThrough";
import StatementRow from "./StatementRow";
import { DID_NOT_GET_IN, sessionDeed, sessionSpan } from "./words";

/**
 * A session as a StatementRow leading to its page: when it started, who did what where, how long it
 * lasted and from which address, and the AI client it was opened for, when there was one. length replaces the plain duration.
 */
export default function SessionRow({
  session,
  principalName,
  length = sessionSpan(session),
}: {
  session: Session;
  principalName: ReturnType<typeof usePrincipalName>;
  length?: ReactNode;
}) {
  return (
    <StatementRow
      mark={<SessionAvatar session={session} />}
      title={
        <time
          dateTime={session.started_at}
          title={formatDateFull(session.started_at)}
        >
          {formatRelative(session.started_at)}
        </time>
      }
      to={`/sessions/${session.uid}`}
      facts={[
        <>
          {session.authenticated && <>{length} · </>}From {session.ip_address}
        </>,
        ...(session.client_name ? [<SessionThrough session={session} />] : []),
      ]}
      warning={!session.authenticated && DID_NOT_GET_IN}
    >
      <b className="font-semibold">
        <bdi>{sessionActor(session, principalName)}</bdi>
      </b>{" "}
      {sessionDeed(session)}{" "}
      <b className="font-semibold">
        <bdi>{sessionDeviceName(session)}</bdi>
      </b>
      {session.principal && (
        <>
          {" "}
          as{" "}
          <b className="font-semibold">
            <bdi>{session.username}</bdi>
          </b>
        </>
      )}
    </StatementRow>
  );
}

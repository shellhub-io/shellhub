import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import type { Session } from "@/client";
import DataTable, { type Column } from "@/components/common/DataTable";
import type { usePrincipalName } from "@/hooks/usePrincipalName";
import { formatDateFull, formatRelative } from "@/utils/date";
import { sessionDeviceName } from "@/utils/session";
import { sessionActor } from "./sessionActor";
import SessionAvatar from "./SessionAvatar";
import SessionThrough from "./SessionThrough";
import { DID_NOT_GET_IN, sessionDeed } from "./words";

/**
 * The sessions as sentences broken into columns: a row still reads left to right as who, from which
 * address, did what on which device and as whom, and a column compares the sessions. It offers no
 * sorting, since it holds one page of a list the server orders. A session without a principal, in a
 * legacy namespace, names its login as who and leaves the login column empty. The whole row is the
 * link to its session, except where length, which draws how long it lasted, has a control of its
 * own. isPlaceholderData is DataTable's.
 */
export default function SessionTable({
  sessions,
  principalName,
  length,
  isPlaceholderData,
}: {
  sessions: Session[];
  principalName: ReturnType<typeof usePrincipalName>;
  length: (session: Session) => ReactNode;
  isPlaceholderData?: boolean;
}) {
  const columns: Column<Session>[] = [
    {
      key: "who",
      header: "Who",
      render: (session) => (
        <div className="flex items-center gap-3">
          <SessionAvatar session={session} />
          <div className="min-w-0">
            <Link
              to={`/sessions/${session.uid}`}
              className="break-words font-semibold text-text-primary after:absolute after:inset-0 group-hover:underline"
            >
              <bdi>{sessionActor(session, principalName)}</bdi>
            </Link>
            <p className="break-words text-sm text-text-muted">
              from {session.ip_address}
            </p>
            {session.client_name && (
              <p className="break-words text-sm text-text-muted">
                <SessionThrough session={session} />
              </p>
            )}
            {!session.authenticated && (
              <p className="text-sm text-accent-red">{DID_NOT_GET_IN}</p>
            )}
          </div>
        </div>
      ),
    },
    {
      key: "device",
      header: "Device",
      render: (session) => (
        <span className="break-words text-text-primary">
          <span className="text-text-secondary">{sessionDeed(session)}</span>{" "}
          <b className="font-semibold">
            <bdi>{sessionDeviceName(session)}</bdi>
          </b>
        </span>
      ),
    },
    {
      key: "login",
      header: "Login",
      render: ({ principal, username }) =>
        principal && (
          <span className="break-words text-text-primary">
            <span className="text-text-secondary">as</span>{" "}
            <b className="font-semibold">
              <bdi>{username}</bdi>
            </b>
          </span>
        ),
    },
    {
      key: "when",
      header: "When",
      render: (session) => (
        <>
          <time
            dateTime={session.started_at}
            title={formatDateFull(session.started_at)}
            className="relative whitespace-nowrap text-text-primary"
          >
            {formatRelative(session.started_at)}
          </time>
          <div className="text-sm text-text-muted">{length(session)}</div>
        </>
      ),
    },
  ];

  return (
    <DataTable
      label="Sessions"
      columns={columns}
      data={sessions}
      rowKey={(session) => session.uid}
      rowClassName={() => "relative hover:bg-hover-subtle"}
      isPlaceholderData={isPlaceholderData}
    />
  );
}

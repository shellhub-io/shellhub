import { CommandLineIcon, XCircleIcon } from "@heroicons/react/24/outline";
import { PlayIcon } from "@heroicons/react/24/solid";
import { cn } from "@shellhub/design-system/cn";
import {
  Callout,
  IconButton,
  Spinner,
} from "@shellhub/design-system/primitives";
import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { paginatedQueryOptions } from "@/api/pagination";
import { getSessions, getSessionsQueryKey, type Session } from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import DataTable, { type Column } from "@/components/common/DataTable";
import EmptyCell from "@/components/common/EmptyCell";
import PageHeader from "@/components/common/PageHeader";
import Pagination from "@/components/common/Pagination";
import RestrictedAction from "@/components/common/RestrictedAction";
import SessionLength from "@/components/friendly/SessionLength";
import SessionRow from "@/components/friendly/SessionRow";
import SessionTable from "@/components/friendly/SessionTable";
import { useNavSectionTitle } from "@/components/layout/navSections";
import RecordingActionsMenu from "@/components/sessions/RecordingActionsMenu";
import RecordingPaywallDialog from "@/components/sessions/RecordingPaywallDialog";
import {
  sessionColumns,
  sessionRowClassName,
} from "@/components/sessions/sessionColumns";
import SessionPrincipal from "@/components/sessions/SessionPrincipal";
import { features } from "@/edition";
import { useIsDesktop } from "@/hooks/useIsDesktop";
import { useLocalRecordings } from "@/hooks/useLocalRecordings";
import { usePagedList } from "@/hooks/usePagedList";
import { usePrincipalName } from "@/hooks/usePrincipalName";
import { useRecordingPermissions } from "@/hooks/useRecordingPermissions";
import { useSessionRecording } from "@/hooks/useSessionRecording";
import { useCloseSession } from "@/hooks/useSessionRequests";
import { useFriendly } from "@/stores/interfaceStore";
import { formatDuration } from "@/utils/date";
import { PER_PAGE } from "@/utils/pagination";
import { AVAILABLE_WHEN_SESSION_ENDS } from "@/utils/recordings";
import { sessionHasTerminal } from "@/utils/session";

const PLAY_BTN =
  "inline-flex items-center gap-1.5 px-2.5 py-1.5 text-2xs font-semibold text-white bg-primary rounded-md hover:bg-primary-600 transition-colors disabled:opacity-dim disabled:cursor-not-allowed disabled:hover:bg-primary";

type SessionsParams = {
  page: number;
};

const DEFAULTS: SessionsParams = { page: 1 };

function CloseButton({ onClose }: { onClose: () => Promise<unknown> }) {
  const [closing, setClosing] = useState(false);

  const handleClick = async (e: React.MouseEvent) => {
    e.stopPropagation();
    setClosing(true);
    try {
      await onClose();
    } finally {
      setClosing(false);
    }
  };

  return (
    <IconButton
      variant="danger"
      title="Close session"
      aria-label="Close session"
      disabled={closing}
      onClick={(e) => void handleClick(e)}
    >
      <XCircleIcon className="w-4 h-4" strokeWidth={2} />
    </IconButton>
  );
}

function SessionActions({
  session,
  playing,
  premium,
  onPlay,
  onDownload,
  onClose,
}: {
  session: Session;
  playing: boolean;
  premium: boolean;
  onPlay: (canPlay: boolean) => void;
  onDownload: () => void;
  onClose: () => Promise<unknown>;
}) {
  const { available: canPlay, read } = useRecordingPermissions(
    session.uid,
    session.recorded,
  );
  const hasTerminal = sessionHasTerminal(session);
  const recordingPartial = session.active && canPlay;
  const playHint = !canPlay
    ? "This session was not recorded"
    : recordingPartial
      ? AVAILABLE_WHEN_SESSION_ENDS
      : "Play recording";

  return (
    <div className="flex items-center justify-end gap-1.5">
      {hasTerminal && (
        <RestrictedAction permission={read}>
          <button
            type="button"
            className={PLAY_BTN}
            disabled={playing || recordingPartial || (!canPlay && premium)}
            title={playHint}
            aria-label="Play recording"
            onClick={(e) => {
              e.stopPropagation();
              onPlay(canPlay);
            }}
          >
            {playing ? (
              <Spinner size="xs" tone="onPrimary" />
            ) : (
              <PlayIcon className="w-3.5 h-3.5" />
            )}
            Play
          </button>
        </RestrictedAction>
      )}
      {session.active && (
        <RestrictedAction permission="SessionClose">
          <CloseButton onClose={onClose} />
        </RestrictedAction>
      )}
      {hasTerminal && canPlay && (
        <div
          role="presentation"
          className="flex items-center gap-1"
          onClick={(e) => e.stopPropagation()}
        >
          <RecordingActionsMenu
            sessionUid={session.uid}
            recorded={session.recorded}
            seats={session.events?.seats}
            active={session.active}
            onDownload={onDownload}
          />
        </div>
      )}
    </div>
  );
}

/**
 * The sessions list: who connected to what, when, and for how long. The friendly interface tells
 * each session as a sentence, broken into columns where there is room for them.
 */
export default function Sessions() {
  const friendly = useFriendly();
  const desktop = useIsDesktop();
  const sectionTitle = useNavSectionTitle("/sessions");
  const principalName = usePrincipalName();
  const {
    rows: sessions,
    isLoading,
    isPlaceholderData,
    error,
    pagination,
  } = usePagedList({
    defaults: DEFAULTS,
    query: ({ page }: SessionsParams) =>
      paginatedQueryOptions(getSessions, getSessionsQueryKey, {
        query: { page, per_page: PER_PAGE },
      }),
  });
  const closeSession = useCloseSession();
  const navigate = useNavigate();
  const premium = features().paid;
  const [playTarget, setPlayTarget] = useState<string | null>(null);
  const [upsellOpen, setUpsellOpen] = useState(false);
  const {
    isLoading: logsLoading,
    error: logsError,
    play,
    download,
  } = useSessionRecording();

  useLocalRecordings();

  const handlePlay = async (s: Session, canPlay: boolean) => {
    if (!canPlay) {
      setUpsellOpen(true);
      return;
    }
    setPlayTarget(s.uid);
    await play(s);
    setPlayTarget(null);
  };

  const closeOf = (s: Session) => () =>
    closeSession.mutateAsync({
      path: { uid: s.uid },
      body: { device: s.device_uid ?? s.device?.uid ?? "" },
    });

  const sessionLength = (s: Session) => (
    <SessionLength
      session={s}
      playing={logsLoading && playTarget === s.uid}
      onPlay={() => void handlePlay(s, true)}
      onClose={closeOf(s)}
    />
  );

  const sessionActions = (s: Session) => (
    <SessionActions
      session={s}
      playing={logsLoading && playTarget === s.uid}
      premium={premium}
      onPlay={(canPlay) => void handlePlay(s, canPlay)}
      onDownload={() => void download(s)}
      onClose={closeOf(s)}
    />
  );

  const columns: Column<Session>[] = [
    sessionColumns.active,
    sessionColumns.type,
    sessionColumns.device,
    {
      key: "principal",
      header: "Principal",
      render: (s) =>
        s.principal ? (
          <div className="min-w-0 space-y-1">
            <SessionPrincipal
              principal={s.principal}
              name={principalName(s.principal)}
            />
            {s.client_name && (
              <p
                className="max-w-xs truncate text-2xs text-text-muted"
                title={s.intent}
              >
                via <bdi>{s.client_name}</bdi>
                {s.intent && (
                  <>
                    : <bdi>{s.intent}</bdi>
                  </>
                )}
              </p>
            )}
          </div>
        ) : (
          <EmptyCell />
        ),
    },
    sessionColumns.username,
    {
      key: "ip",
      header: "IP Address",
      render: (s) => (
        <code className="text-xs font-mono text-text-muted bg-surface px-1.5 py-0.5 rounded">
          {s.ip_address}
        </code>
      ),
    },
    sessionColumns.started,
    {
      key: "duration",
      header: "Duration",
      render: (s) => (
        <span className="text-xs font-mono text-text-secondary tabular-nums whitespace-nowrap">
          {formatDuration(s.started_at, s.last_seen, s.active)}
        </span>
      ),
    },
    {
      key: "actions",
      header: "",
      render: sessionActions,
    },
  ];

  return (
    <div>
      <PageHeader
        icon={<CommandLineIcon className="w-6 h-6" />}
        overline={sectionTitle}
        title="Sessions"
        description="View and monitor all SSH connections to your devices"
      />

      <ApiErrorCallout error={error} />

      {logsError && (
        <Callout variant="error" className="mb-4">
          {logsError}
        </Callout>
      )}

      {friendly && sessions.length > 0 ? (
        <>
          {desktop ? (
            <SessionTable
              sessions={sessions}
              principalName={principalName}
              length={sessionLength}
              isPlaceholderData={isPlaceholderData}
            />
          ) : (
            <ul
              className={cn("friendly-rows", isPlaceholderData && "opacity-60")}
            >
              {sessions.map((session) => (
                <SessionRow
                  key={session.uid}
                  session={session}
                  principalName={principalName}
                  length={sessionLength(session)}
                />
              ))}
            </ul>
          )}
          <Pagination {...pagination} itemLabel="session" />
        </>
      ) : (
        <DataTable
          columns={columns}
          data={sessions}
          rowKey={(s) => s.uid}
          isLoading={isLoading}
          isPlaceholderData={isPlaceholderData}
          loadingMessage="Loading sessions..."
          {...pagination}
          itemLabel="session"
          onRowClick={(s) => void navigate(`/sessions/${s.uid}`)}
          rowClassName={sessionRowClassName}
          emptyState={
            <div className="text-center">
              <CommandLineIcon
                className="w-10 h-10 text-text-muted/30 mx-auto mb-3"
                strokeWidth={1}
              />
              <p className="text-xs font-mono text-text-muted">
                No sessions found
              </p>
            </div>
          }
        />
      )}

      <RecordingPaywallDialog
        open={upsellOpen}
        onClose={() => setUpsellOpen(false)}
      />
    </div>
  );
}

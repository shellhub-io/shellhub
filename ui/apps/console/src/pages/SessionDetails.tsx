import {
  ClockIcon,
  ShieldExclamationIcon,
  ShieldCheckIcon,
  XCircleIcon,
  CommandLineIcon,
  FolderOpenIcon,
  BoltIcon,
  ComputerDesktopIcon,
  VideoCameraIcon,
  ArrowRightCircleIcon,
  CheckCircleIcon,
  KeyIcon,
  ArrowsRightLeftIcon,
  SignalIcon,
  InformationCircleIcon,
  CpuChipIcon,
  TrashIcon,
  ArrowDownTrayIcon,
} from "@heroicons/react/24/outline";
import { PlayIcon } from "@heroicons/react/24/solid";
import { cn } from "@shellhub/design-system/cn";
import {
  Badge,
  Button,
  Card,
  IconButton,
} from "@shellhub/design-system/primitives";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useParams } from "react-router-dom";
import { getSessionOptions } from "@/client";
import Breadcrumb from "@/components/common/Breadcrumb";
import InfoItem from "@/components/common/InfoItem";
import ObjectName from "@/components/common/ObjectName";
import PageLoader from "@/components/common/PageLoader";
import ResourceNotFound from "@/components/common/ResourceNotFound";
import SegmentedTabs from "@/components/common/SegmentedTabs";
import SessionAbout from "@/components/friendly/SessionAbout";
import SessionHeadline from "@/components/friendly/SessionHeadline";
import DeleteRecordingDialog from "@/components/sessions/DeleteRecordingDialog";
import SessionPrincipal from "@/components/sessions/SessionPrincipal";
import SessionTypeBadge from "@/components/sessions/SessionTypeBadge";
import { useLocalRecordings } from "@/hooks/useLocalRecordings";
import { usePrincipalName } from "@/hooks/usePrincipalName";
import { useRecordingPermissions } from "@/hooks/useRecordingPermissions";
import { useCloseSession } from "@/hooks/useSessionRequests";
import { useFriendly } from "@/stores/interfaceStore";
import { isolate } from "@/utils/bidi";
import { AVAILABLE_WHEN_SESSION_ENDS, recordingId } from "@/utils/recordings";
import {
  sessionDeviceName,
  sessionTerminal,
  terminalSeats,
} from "@/utils/session";
import type { Session } from "../client";
import ConfirmDialog from "../components/common/ConfirmDialog";
import CopyButton from "../components/common/CopyButton";
import DeviceChip from "../components/common/DeviceChip";
import DistroIcon from "../components/common/DistroIcon";
import RestrictedAction from "../components/common/RestrictedAction";
import { useSessionRecording } from "../hooks/useSessionRecording";
import { formatDateFull, formatRelative, formatDuration } from "../utils/date";

type EventStatus = "success" | "error" | "info" | "active" | "muted";

interface TLEvent {
  id: string;
  icon: React.ReactNode;
  title: string;
  detail?: string;
  status: EventStatus;
}

function buildTimeline(session: Session): TLEvent[] {
  const types = session.events?.types ?? [];
  const events: TLEvent[] = [];

  events.push({
    id: "connect",
    icon: <ArrowRightCircleIcon className="w-3.5 h-3.5" strokeWidth={2} />,
    title: "Connection established",
    detail: `from ${session.ip_address}`,
    status: "info",
  });

  events.push({
    id: "auth",
    icon: session.authenticated ? (
      <ShieldCheckIcon className="w-3.5 h-3.5" strokeWidth={2} />
    ) : (
      <ShieldExclamationIcon className="w-3.5 h-3.5" strokeWidth={2} />
    ),
    title: session.authenticated ? "Authenticated" : "Authentication failed",
    detail: `as ${session.username}`,
    status: session.authenticated ? "success" : "error",
  });

  if (types.includes("auth-agent-req")) {
    events.push({
      id: "agent",
      icon: <KeyIcon className="w-3.5 h-3.5" strokeWidth={2} />,
      title: "Agent forwarding enabled",
      status: "info",
    });
  }

  if (types.includes("pty-req")) {
    events.push({
      id: "pty",
      icon: <ComputerDesktopIcon className="w-3.5 h-3.5" strokeWidth={2} />,
      title: "Pseudo-terminal opened",
      detail: sessionTerminal(session),
      status: "info",
    });
  }

  if (types.includes("subsystem")) {
    events.push({
      id: "type",
      icon: <FolderOpenIcon className="w-3.5 h-3.5" strokeWidth={2} />,
      title: "SFTP subsystem started",
      status: "info",
    });
  } else if (types.includes("exec")) {
    events.push({
      id: "type",
      icon: <BoltIcon className="w-3.5 h-3.5" strokeWidth={2} />,
      title: "Command executed",
      status: "info",
    });
  } else if (types.includes("shell")) {
    events.push({
      id: "type",
      icon: <CommandLineIcon className="w-3.5 h-3.5" strokeWidth={2} />,
      title: "Shell session started",
      status: "info",
    });
  }

  if (types.includes("tcpip-forward")) {
    events.push({
      id: "forward",
      icon: <ArrowsRightLeftIcon className="w-3.5 h-3.5" strokeWidth={2} />,
      title: "Port forwarding enabled",
      status: "info",
    });
  }

  if (types.includes("signal")) {
    events.push({
      id: "signal",
      icon: <SignalIcon className="w-3.5 h-3.5" strokeWidth={2} />,
      title: "Signal sent",
      status: "info",
    });
  }

  if (session.recorded) {
    events.push({
      id: "recording",
      icon: <VideoCameraIcon className="w-3.5 h-3.5" strokeWidth={2} />,
      title: "Session recorded",
      status: "info",
    });
  }

  events.push({
    id: "end",
    icon: session.active ? null : (
      <CheckCircleIcon className="w-3.5 h-3.5" strokeWidth={2} />
    ),
    title: session.active ? "Session active" : "Session closed",
    detail: session.active
      ? `started ${formatRelative(session.started_at)}`
      : `closed ${formatRelative(session.last_seen)}`,
    status: session.active ? "active" : "muted",
  });

  return events;
}

const NODE_COLORS: Record<EventStatus, string> = {
  success: "text-accent-green border-accent-green/50 bg-accent-green/10",
  error: "text-accent-red border-accent-red/50 bg-accent-red/10",
  info: "text-primary border-primary/40 bg-primary/10",
  active: "text-accent-green border-accent-green/50 bg-accent-green/10",
  muted: "text-text-muted border-border bg-surface",
};

function TimelineNode({ event, isLast }: { event: TLEvent; isLast: boolean }) {
  const titleColor =
    event.status === "error"
      ? "text-accent-red"
      : event.status === "active"
        ? "text-accent-green"
        : event.status === "muted"
          ? "text-text-muted"
          : "text-text-primary";

  return (
    <div className="flex gap-3.5">
      <div className="flex flex-col items-center shrink-0">
        <div
          className={cn(
            "w-6 h-6 rounded-full border flex items-center justify-center",
            NODE_COLORS[event.status],
          )}
        >
          {event.status === "active" && event.icon === null ? (
            <span className="relative flex w-2 h-2">
              <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-accent-green opacity-60" />
              <span className="relative inline-flex rounded-full w-2 h-2 bg-accent-green" />
            </span>
          ) : (
            event.icon
          )}
        </div>
        {!isLast && (
          <div className="w-px flex-1 bg-border/60 my-1 min-h-[20px]" />
        )}
      </div>

      <div className={cn(isLast ? "pb-0" : "pb-4", "min-w-0")}>
        <p
          className={cn("text-sm font-mono font-medium leading-6", titleColor)}
        >
          {event.title}
        </p>
        {event.detail && (
          <p className="text-xs font-mono text-text-muted mt-0.5">
            {event.detail}
          </p>
        )}
      </div>
    </div>
  );
}

function DurationStat({
  startedAt,
  lastSeen,
  active,
}: {
  startedAt: string;
  lastSeen: string;
  active: boolean;
}) {
  const duration = formatDuration(startedAt, lastSeen, active);
  return (
    <span className="inline-flex items-center gap-1 px-2 py-0.5 text-2xs font-mono font-semibold rounded-md border bg-surface text-text-secondary border-border tabular-nums">
      <ClockIcon className="w-3 h-3 text-text-muted" strokeWidth={2} />
      {duration}
    </span>
  );
}

/**
 * Everything about one session: who, from where, for how long, and the recording if there is
 * one. An open session can be closed from here, which disconnects it. The friendly interface tells
 * what happened in it as steps, and lists the rest under them.
 */
export default function SessionDetails() {
  const { uid } = useParams<{ uid: string }>();
  const {
    data: session,
    isLoading,
    error,
  } = useQuery(getSessionOptions({ path: { uid: uid! } }));
  const principalName = usePrincipalName();
  const friendly = useFriendly();

  const closeSession = useCloseSession();
  const {
    isLoading: logsLoading,
    isDownloading,
    error: logsError,
    failedRecording,
    deleted,
    play,
    download,
  } = useSessionRecording();
  useLocalRecordings();

  const [showClose, setShowClose] = useState(false);
  const [showDeleteLogs, setShowDeleteLogs] = useState(false);
  const [closeError, setCloseError] = useState<string | null>(null);
  const [seat, setSeat] = useState(0);
  const [removed, setRemoved] = useState<string[]>([]);
  const terminals = session ? terminalSeats(session) : [];
  const pickedSeat = terminals.includes(seat) ? seat : (terminals[0] ?? 0);
  const permissions = useRecordingPermissions(
    uid!,
    session?.recorded ?? false,
    pickedSeat,
  );

  const handleClose = async () => {
    if (!uid || !session) return;
    setCloseError(null);
    try {
      await closeSession.mutateAsync({
        path: { uid },
        body: { device: session.device_uid ?? session.device?.uid ?? "" },
      });
      setShowClose(false);
    } catch {
      setCloseError("Failed to close session. Check your permissions.");
    }
  };

  if (isLoading) {
    return <PageLoader label="Loading session" />;
  }

  if (error || !session) {
    return (
      <ResourceNotFound
        icon={CommandLineIcon}
        resource="Session"
        backTo="/sessions"
      />
    );
  }

  const timeline = buildTimeline(session);
  const canDelete = !(session.active && session.recorded);
  const terminalTabs = permissions.available && terminals.length > 1 && (
    <SegmentedTabs
      label="Terminal"
      tabs={terminals.map((terminalSeat, i) => ({
        label: `Terminal ${i + 1}`,
        value: String(terminalSeat),
      }))}
      value={String(pickedSeat)}
      onChange={(value) => setSeat(Number(value))}
    />
  );
  const pickedId = recordingId(session.uid, pickedSeat);
  const pickedDeleted =
    deleted.includes(pickedId) || removed.includes(pickedId);

  return (
    <div className="animate-fade-in">
      <Breadcrumb
        items={[
          { label: "Sessions", to: "/sessions" },
          { label: session.uid.slice(0, 8), title: session.uid },
        ]}
      />

      <div className="flex flex-col sm:flex-row sm:items-start justify-between gap-4 mb-8">
        {friendly ? (
          <SessionHeadline session={session} principalName={principalName} />
        ) : (
          <div className="flex items-start gap-4">
            <div className="relative shrink-0">
              <div className="w-14 h-14 rounded-xl bg-primary/10 border border-primary/20 flex items-center justify-center">
                <CommandLineIcon className="w-7 h-7 text-primary" />
              </div>
              <span
                className={cn(
                  "absolute -bottom-1 -right-1 w-4 h-4 rounded-full border-2 border-background",
                  session.active
                    ? "bg-accent-green shadow-[0_0_8px_rgba(130,165,104,0.5)]"
                    : "bg-text-muted/40",
                )}
              />
            </div>

            <div>
              <div className="flex items-center gap-2">
                <h1 className="text-2xl font-bold text-text-primary font-mono">
                  {session.uid.slice(0, 8)}
                </h1>
                <CopyButton text={session.uid} />
              </div>
              <div className="flex items-center gap-2 mt-1.5 flex-wrap">
                <span
                  className={cn(
                    "inline-flex items-center gap-1 px-2 py-0.5 text-2xs font-semibold rounded-md",
                    session.active
                      ? "bg-accent-green/10 text-accent-green border border-accent-green/20"
                      : "bg-text-muted/10 text-text-muted border border-border",
                  )}
                >
                  <span
                    className={cn(
                      "w-1.5 h-1.5 rounded-full",
                      session.active ? "bg-accent-green" : "bg-text-muted/60",
                    )}
                  />
                  {session.active ? "Active" : "Closed"}
                </span>
                {!session.authenticated && (
                  <Badge color="red" shape="pill">
                    <ShieldExclamationIcon
                      className="w-3 h-3"
                      strokeWidth={2}
                    />
                    not authenticated
                  </Badge>
                )}
                <SessionTypeBadge session={session} />
                <DurationStat
                  startedAt={session.started_at}
                  lastSeen={session.last_seen}
                  active={session.active}
                />
                {session.active && (
                  <RestrictedAction permission="SessionClose">
                    <Button
                      variant="dangerSoft"
                      size="sm"
                      icon={<XCircleIcon className="w-3 h-3" strokeWidth={2} />}
                      onClick={() => setShowClose(true)}
                    >
                      close
                    </Button>
                  </RestrictedAction>
                )}
              </div>
            </div>
          </div>
        )}

        <div className="flex items-center gap-2 shrink-0">
          {!friendly && terminalTabs}
          {!friendly && permissions.available && pickedDeleted && (
            <span className="text-xs text-text-muted">
              This terminal&apos;s recording was deleted
            </span>
          )}
          {!friendly && permissions.available && !pickedDeleted && (
            <>
              <RestrictedAction permission={permissions.read}>
                <Button
                  icon={<PlayIcon className="w-4 h-4" />}
                  loading={logsLoading}
                  disabled={session.active}
                  title={
                    session.active ? AVAILABLE_WHEN_SESSION_ENDS : undefined
                  }
                  onClick={() => void play(session, pickedSeat)}
                >
                  {logsLoading ? "Loading…" : "Play Recording"}
                </Button>
              </RestrictedAction>
              <RestrictedAction permission={permissions.read}>
                <IconButton
                  size="lg"
                  type="button"
                  title={
                    session.active
                      ? AVAILABLE_WHEN_SESSION_ENDS
                      : "Download recording"
                  }
                  aria-label="Download recording"
                  className="border border-border"
                  disabled={isDownloading || session.active}
                  onClick={() => void download(session, pickedSeat)}
                >
                  <ArrowDownTrayIcon className="w-4 h-4" />
                </IconButton>
              </RestrictedAction>
              {canDelete && (
                <RestrictedAction permission={permissions.remove}>
                  <IconButton
                    variant="danger"
                    size="lg"
                    type="button"
                    title="Delete recording"
                    aria-label="Delete recording"
                    className="border border-border"
                    onClick={() => setShowDeleteLogs(true)}
                  >
                    <TrashIcon className="w-4 h-4" />
                  </IconButton>
                </RestrictedAction>
              )}
            </>
          )}
          {session.active && (
            <RestrictedAction permission="SessionClose">
              <Button
                variant="dangerSoft"
                icon={<XCircleIcon className="w-4 h-4" strokeWidth={2} />}
                onClick={() => setShowClose(true)}
              >
                Close Session
              </Button>
            </RestrictedAction>
          )}
        </div>
      </div>

      {friendly ? (
        <SessionAbout session={session} principalName={principalName} />
      ) : (
        <div className="grid grid-cols-1 lg:grid-cols-3 gap-5">
          <Card className="lg:col-span-2 p-5">
            <h3 className="text-xs font-semibold text-text-primary flex items-center gap-2 mb-5">
              <ClockIcon className="w-4 h-4 text-primary" />
              Session flow
            </h3>
            {timeline.map((event, i) => (
              <TimelineNode
                key={event.id}
                event={event}
                isLast={i === timeline.length - 1}
              />
            ))}
          </Card>

          <div className="space-y-5">
            <Card className="p-5 space-y-4">
              <h3 className="text-xs font-semibold text-text-primary flex items-center gap-2">
                <InformationCircleIcon className="w-4 h-4 text-primary" />
                Details
              </h3>
              <dl className="space-y-3">
                <InfoItem
                  label="Session UID"
                  value={session.uid}
                  mono
                  copyable
                  truncate={8}
                />
                {session.principal && (
                  <InfoItem label="Principal">
                    <SessionPrincipal
                      principal={session.principal}
                      name={principalName(session.principal)}
                    />
                  </InfoItem>
                )}
                {session.client_name && (
                  <InfoItem
                    label="AI client"
                    value={isolate(session.client_name)}
                  />
                )}
                {session.intent && (
                  <InfoItem label="Intent" value={isolate(session.intent)} />
                )}
                <InfoItem label="Login">
                  <code className="text-xs font-mono">{session.username}</code>
                </InfoItem>
                <InfoItem
                  label="From"
                  value={session.ip_address}
                  mono
                  copyable
                />
                <InfoItem label="Origin" value={session.web ? "Web" : "SSH"} />
                <InfoItem
                  label="Started"
                  value={formatDateFull(session.started_at)}
                />
                {!session.active && (
                  <InfoItem label="Ended">
                    <span className="text-sm text-text-primary font-medium">
                      {formatRelative(session.last_seen)}
                    </span>
                    <span className="text-2xs text-text-muted">
                      {formatDateFull(session.last_seen)}
                    </span>
                  </InfoItem>
                )}
              </dl>
            </Card>

            {session.device?.uid && (
              <Card className="p-5 space-y-4">
                <div className="flex items-center justify-between">
                  <h3 className="text-xs font-semibold text-text-primary flex items-center gap-2">
                    <CpuChipIcon className="w-4 h-4 text-primary" />
                    Device
                  </h3>
                  <DeviceChip
                    uid={session.device.uid}
                    name={sessionDeviceName(session)}
                    online={session.device.online}
                    osId={session.device.info?.id}
                  />
                </div>
                {session.device.info && (
                  <dl className="space-y-3">
                    <InfoItem label="OS">
                      <DistroIcon
                        id={session.device.info.id}
                        className="text-[0.85rem] leading-none text-text-muted shrink-0"
                      />
                      <span className="text-sm text-text-primary font-medium">
                        {session.device.info.pretty_name}
                      </span>
                    </InfoItem>
                    <InfoItem
                      label="Architecture"
                      value={session.device.info.arch}
                      mono
                    />
                    <InfoItem
                      label="Agent Version"
                      value={session.device.info.version}
                      mono
                    />
                  </dl>
                )}
              </Card>
            )}
          </div>
        </div>
      )}

      <DeleteRecordingDialog
        open={showDeleteLogs}
        onClose={() => setShowDeleteLogs(false)}
        sessionUid={session.uid}
        recorded={session.recorded}
        seats={[pickedSeat]}
        onDeleted={() =>
          setRemoved((ids) => [...ids, recordingId(session.uid, pickedSeat)])
        }
      />

      <ConfirmDialog
        open={showClose}
        onClose={() => {
          setShowClose(false);
          setCloseError(null);
        }}
        onConfirm={handleClose}
        icon={<XCircleIcon />}
        title="Close session"
        description={
          <>
            <ObjectName>{session.username}</ObjectName> is disconnected from{" "}
            <ObjectName>{sessionDeviceName(session)}</ObjectName>.
          </>
        }
        confirmLabel="Close session"
        variant="danger"
        errorMessage={closeError}
      />

      {logsError && failedRecording === pickedId && (
        <div className="fixed bottom-4 left-1/2 -translate-x-1/2 z-banner px-4 py-2.5 bg-accent-red/10 border border-accent-red/30 text-accent-red text-sm rounded-lg shadow-lg">
          {logsError}
        </div>
      )}
    </div>
  );
}

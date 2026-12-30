import {
  MagnifyingGlassIcon,
  PlayCircleIcon,
  PlusIcon,
  XMarkIcon,
} from "@heroicons/react/24/outline";
import { ShellHubLogo } from "@shellhub/design-system/primitives";
import { Fragment, type ReactNode } from "react";
import { Link, useLocation } from "react-router-dom";
import { useNavSections, type NavItem } from "@/components/layout/navSections";
import { features } from "@/edition";
import { useDevices } from "@/hooks/useDevices";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useNamespaces } from "@/hooks/useNamespaceRequests";
import { useWorkspaceTabs } from "@/hooks/useWorkspaceTabs";
import { useCommandPaletteStore } from "@/stores/commandPaletteStore";
import {
  useOrderedWindows,
  useTerminalStore,
  useWindowShown,
  type ConnectionStatus,
} from "@/stores/terminalStore";
import MissionCard from "./MissionCard";
import { useWaitingDevices } from "./useWaitingDevices";
import WorkspaceMenu from "./WorkspaceMenu";

const DEVICES_LISTED = 4;
const DEVICES_REFRESH_MS = 30_000;

const DOT: Record<ConnectionStatus, string> = {
  connected: "on",
  connecting: "wait",
  disconnected: "bad",
};

function isAt(pathname: string, to: string): boolean {
  return pathname === to || pathname.startsWith(`${to}/`);
}

function badgeOf(item: NavItem): string | undefined {
  if (item.premium && !features().paid) return "Pro";
  return item.beta ? "Beta" : undefined;
}

function SideTitle({ children }: { children: ReactNode }) {
  return (
    <h2 className="px-3 pb-1 pt-4 !font-[family-name:var(--f-body)] text-sm font-semibold text-text-muted">
      {children}
    </h2>
  );
}

function SideLink({
  to,
  current,
  onClick,
  children,
}: {
  to: string;
  current: boolean;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <Link
      to={to}
      onClick={onClick}
      aria-current={current ? "page" : undefined}
      className="friendly-nav"
    >
      {children}
    </Link>
  );
}

function OpenWindow({
  shown,
  label,
  mark,
  onShow,
  onClose,
}: {
  shown: boolean;
  label: string;
  mark: ReactNode;
  onShow: () => void;
  onClose: () => void;
}) {
  return (
    <div className="group relative">
      <button
        type="button"
        onClick={onShow}
        aria-current={shown ? "page" : undefined}
        className="friendly-nav pr-9"
      >
        {mark}
        <span className="min-w-0 flex-1 truncate">{label}</span>
      </button>
      <button
        type="button"
        aria-label={`Close ${label}`}
        onClick={onClose}
        className="absolute right-1.5 top-1/2 flex h-7 w-7 -translate-y-1/2 items-center justify-center rounded-lg text-text-muted hover:bg-hover-strong hover:text-text-primary"
      >
        <XMarkIcon className="h-4 w-4" />
      </button>
    </div>
  );
}

function OpenWindows({ onNavigate }: { onNavigate: () => void }) {
  const ids = useOrderedWindows();
  const sessions = useTerminalStore((s) => s.sessions);
  const recordings = useTerminalStore((s) => s.recordings);
  const close = useTerminalStore((s) => s.close);
  const showRecording = useTerminalStore((s) => s.showRecording);
  const closeRecording = useTerminalStore((s) => s.closeRecording);
  const { showTerminal } = useWorkspaceTabs();

  if (ids.length === 0) return null;

  return (
    <>
      <SideTitle>Open now</SideTitle>
      {ids.map((id) => {
        const session = sessions.find((s) => s.id === id);
        if (session)
          return (
            <OpenWindow
              key={id}
              shown={session.state === "shown"}
              label={
                sessions.some(
                  (s) => s.id !== id && s.deviceUid === session.deviceUid,
                )
                  ? `${session.username}@${session.deviceName}`
                  : session.deviceName
              }
              mark={
                <span
                  className="friendly-dot"
                  data-state={DOT[session.connectionStatus]}
                />
              }
              onShow={() => {
                onNavigate();
                void showTerminal(session);
              }}
              onClose={() => close(id)}
            />
          );
        const recording = recordings.find((r) => r.id === id);
        if (!recording) return null;
        return (
          <OpenWindow
            key={id}
            shown={recording.shown}
            label={recording.title}
            mark={<PlayCircleIcon className="h-5 w-5 shrink-0" />}
            onShow={() => {
              onNavigate();
              showRecording(id);
            }}
            onClose={() => closeRecording(id)}
          />
        );
      })}
    </>
  );
}

function SideNavigation({
  pathname,
  onNavigate,
  onLeave,
}: {
  pathname: string;
  onNavigate: () => void;
  onLeave: () => void;
}) {
  const sections = useNavSections();
  const covered = useWindowShown();
  const waiting = useWaitingDevices().reduce((sum, w) => sum + w.count, 0);
  const canAdd = useHasPermission("DeviceStatusUpdate");
  const { devices } = useDevices({
    status: "accepted",
    perPage: DEVICES_LISTED,
    refetchInterval: DEVICES_REFRESH_MS,
  });
  const deviceListed = devices.some((d) => pathname === `/devices/${d.uid}`);
  const adding = pathname === "/devices/add";

  const isCurrent = (item: NavItem) =>
    !covered &&
    isAt(pathname, item.to) &&
    !(item.to === "/devices" && (deviceListed || (adding && canAdd)));

  return sections.map((section, index) => (
    <Fragment key={section.items[0].to}>
      {section.title && <SideTitle>{section.title}</SideTitle>}
      {section.items.map((item) => (
        <Fragment key={item.to}>
          <SideLink to={item.to} current={isCurrent(item)} onClick={onLeave}>
            <item.icon className="h-5 w-5 shrink-0" />
            <span className="min-w-0 flex-1 truncate">
              {item.to === "/dashboard" ? "Home" : item.label}
            </span>
            {badgeOf(item) && (
              <span className="text-sm text-text-muted">{badgeOf(item)}</span>
            )}
            {item.to === "/dashboard" && waiting > 0 && (
              <span className="friendly-count">
                {waiting}
                <span className="sr-only"> waiting for approval</span>
              </span>
            )}
          </SideLink>
          {item.to === "/devices" && (
            <div className="pl-4">
              {devices.map((device) => (
                <SideLink
                  key={device.uid}
                  to={`/devices/${device.uid}`}
                  current={!covered && pathname === `/devices/${device.uid}`}
                  onClick={onLeave}
                >
                  <span
                    className="friendly-dot"
                    data-state={device.online ? "on" : "off"}
                  />
                  <span className="min-w-0 flex-1 truncate">{device.name}</span>
                  <span className="sr-only">
                    {device.online ? "online" : "offline"}
                  </span>
                </SideLink>
              ))}
              {canAdd && (
                <SideLink
                  to="/devices/add"
                  current={!covered && adding}
                  onClick={onLeave}
                >
                  <PlusIcon className="h-5 w-5 shrink-0" />
                  Add device
                </SideLink>
              )}
            </div>
          )}
        </Fragment>
      ))}
      {index === 0 && <OpenWindows onNavigate={onNavigate} />}
    </Fragment>
  ));
}

/**
 * The sidebar of the friendly interface: the logo, which leads home, every page the classic
 * sidebar leads to, with the open terminals and recordings under Home and the devices seen last
 * under Devices, the missions and, in one
 * button, the namespace and the account.
 * Following a link puts the terminal in view away and then calls onNavigate, so a drawer hosting
 * it can shut. Without a namespace only the account is left.
 */
export default function FriendlySide({
  onNavigate = () => {},
}: {
  onNavigate?: () => void;
}) {
  const { pathname } = useLocation();
  const { namespaces } = useNamespaces();
  const minimizeAll = useTerminalStore((s) => s.minimizeAll);
  const showPalette = useCommandPaletteStore((s) => s.show);
  const hasNamespace = namespaces.length > 0;

  const leave = () => {
    minimizeAll();
    onNavigate();
  };

  return (
    <div className="flex h-full flex-col px-3 pb-3 pt-3">
      <Link
        to="/dashboard"
        onClick={leave}
        className="mb-2 w-fit rounded-lg px-2 pt-1"
      >
        <ShellHubLogo className="h-9" />
      </Link>
      <nav
        aria-label="Main navigation"
        className="-mx-3 min-h-0 flex-1 overflow-y-auto px-3 pb-3"
      >
        {hasNamespace && (
          <>
            <button
              type="button"
              className="friendly-nav"
              onClick={() => {
                onNavigate();
                showPalette("palette");
              }}
            >
              <MagnifyingGlassIcon className="h-5 w-5 shrink-0" />
              Search
            </button>
            <SideNavigation
              pathname={pathname}
              onNavigate={onNavigate}
              onLeave={leave}
            />
          </>
        )}
      </nav>
      {hasNamespace && (
        <MissionCard current={pathname === "/missions"} onClick={leave} />
      )}
      <WorkspaceMenu onDone={onNavigate} />
    </div>
  );
}

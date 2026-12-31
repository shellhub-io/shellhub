import {
  EllipsisHorizontalIcon,
  MagnifyingGlassIcon,
  PlayCircleIcon,
  PlusIcon,
  XMarkIcon,
} from "@heroicons/react/24/outline";
import { SparklesIcon } from "@heroicons/react/24/solid";
import { cn } from "@shellhub/design-system/cn";
import { ShellHubLogo } from "@shellhub/design-system/primitives";
import { useMutation } from "@tanstack/react-query";
import { Fragment, type ReactNode } from "react";
import { Link, useLocation } from "react-router-dom";
import { endWebSshSessionMutation } from "@/client";
import { useNavSections, type NavItem } from "@/components/layout/navSections";
import { features } from "@/edition";
import { useDevices } from "@/hooks/useDevices";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { useIsDesktop } from "@/hooks/useIsDesktop";
import { useNamespaces } from "@/hooks/useNamespaceRequests";
import type { KeptTerminal as Kept } from "@/hooks/useResumeTerminal";
import { useWorkspaceTabs } from "@/hooks/useWorkspaceTabs";
import { useCommandPaletteStore } from "@/stores/commandPaletteStore";
import { useTerminalStore, useWindowShown } from "@/stores/terminalStore";
import KeptTerminal from "./KeptTerminal";
import LeftTerminalTip from "./LeftTerminalTip";
import MissionCard from "./MissionCard";
import { useActiveTerminals } from "./useActiveTerminals";
import { useLeftTerminal } from "./useLeftTerminal";
import { useWaitingCount } from "./useWaitingDevices";
import { WINDOW_DOT } from "./words";
import WorkspaceMenu from "./WorkspaceMenu";

const DEVICES_LISTED = 4;
const DEVICES_REFRESH_MS = 30_000;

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

function SparklingIcon() {
  return (
    <span aria-hidden="true" className="friendly-sparks">
      <SparklesIcon className="h-5 w-5" />
      <i />
      <i />
      <i />
      <i />
      <i />
    </span>
  );
}

function SideLink({
  to,
  current,
  onClick,
  ai = false,
  children,
}: {
  to: string;
  current: boolean;
  onClick: () => void;
  ai?: boolean;
  children: ReactNode;
}) {
  return (
    <Link
      to={to}
      onClick={onClick}
      aria-current={current ? "page" : undefined}
      className={cn("friendly-nav", ai && "friendly-nav-ai")}
    >
      {children}
    </Link>
  );
}

function OpenWindow({
  shown,
  label,
  hint,
  mark,
  onShow,
  onClose,
  children,
}: {
  shown: boolean;
  label: string;
  hint?: string;
  mark: ReactNode;
  onShow: () => void;
  onClose: () => void;
  children?: ReactNode;
}) {
  return (
    <div className="group relative">
      <button
        type="button"
        onClick={onShow}
        aria-current={shown ? "page" : undefined}
        title={hint}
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
      {children}
    </div>
  );
}

function LeftOpen({
  terminal,
  label,
  onNavigate,
}: {
  terminal: Kept;
  label: string;
  onNavigate: () => void;
}) {
  const invalidate = useInvalidateByIds("listWebSshSessions");
  const end = useMutation({
    ...endWebSshSessionMutation(),
    onSettled: invalidate,
  });

  return (
    <KeptTerminal terminal={terminal}>
      {(comeBack, whereabouts) => (
        <>
          <OpenWindow
            shown={false}
            label={label}
            hint={whereabouts}
            mark={
              <span
                className="friendly-dot"
                data-state={terminal.attached ? "on" : "off"}
              />
            }
            onShow={() => {
              onNavigate();
              comeBack();
            }}
            onClose={() => end.mutate({ body: { session: terminal.session } })}
          />
          {end.isError && (
            <p role="alert" className="px-3 text-sm text-accent-red">
              Could not close it. Try again.
            </p>
          )}
        </>
      )}
    </KeptTerminal>
  );
}

function OpenRecordings({ onNavigate }: { onNavigate: () => void }) {
  const recordings = useTerminalStore((s) => s.recordings);
  const showRecording = useTerminalStore((s) => s.showRecording);
  const closeRecording = useTerminalStore((s) => s.closeRecording);

  if (recordings.length === 0) return null;

  return (
    <>
      <SideTitle>Recordings</SideTitle>
      {recordings.map(({ id, title, shown }) => (
        <OpenWindow
          key={id}
          shown={shown}
          label={title}
          mark={<PlayCircleIcon className="h-5 w-5 shrink-0" />}
          onShow={() => {
            onNavigate();
            showRecording(id);
          }}
          onClose={() => closeRecording(id)}
        />
      ))}
    </>
  );
}

function ActiveTerminals({ onNavigate }: { onNavigate: () => void }) {
  const close = useTerminalStore((s) => s.close);
  const { showTerminal } = useWorkspaceTabs();
  const { open, kept, more } = useActiveTerminals();
  const left = useLeftTerminal();
  const isDesktop = useIsDesktop();
  const showAll = useCommandPaletteStore((s) => s.show);

  if (open.length + kept.length + more === 0) return null;

  return (
    <>
      <SideTitle>Active terminals</SideTitle>
      {open.map(({ session, label }) => (
        <OpenWindow
          key={session.id}
          shown={session.state === "shown"}
          label={label}
          mark={
            <span
              className="friendly-dot"
              data-state={WINDOW_DOT[session.connectionStatus]}
            />
          }
          onShow={() => {
            onNavigate();
            void showTerminal(session);
          }}
          onClose={() => close(session.id)}
        >
          {isDesktop && left?.id === session.id && (
            <LeftTerminalTip
              key={open.map((other) => other.session.id).join()}
              name={session.deviceName}
              side="right"
            />
          )}
        </OpenWindow>
      ))}
      {kept.map(({ terminal, label }) => (
        <LeftOpen
          key={terminal.session}
          terminal={terminal}
          label={label}
          onNavigate={onNavigate}
        />
      ))}
      {more > 0 && (
        <button
          type="button"
          className="friendly-nav"
          onClick={() => {
            onNavigate();
            showAll("resume");
          }}
        >
          <EllipsisHorizontalIcon className="h-5 w-5 shrink-0" />
          {more} more
        </button>
      )}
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
  const waiting = useWaitingCount();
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
          <SideLink
            to={item.to}
            current={isCurrent(item)}
            onClick={onLeave}
            ai={item.to === "/ai"}
          >
            {item.to === "/ai" ? (
              <SparklingIcon />
            ) : (
              <item.icon className="h-5 w-5 shrink-0" />
            )}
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
      {index === 0 && (
        <>
          <ActiveTerminals onNavigate={onNavigate} />
          <OpenRecordings onNavigate={onNavigate} />
        </>
      )}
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
        <ShellHubLogo fill="currentColor" className="h-9 text-primary" />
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

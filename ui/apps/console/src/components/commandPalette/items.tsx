import {
  MagnifyingGlassIcon,
  ArrowRightStartOnRectangleIcon,
  CpuChipIcon,
  PlusIcon,
  ChevronDoubleRightIcon,
  ChevronRightIcon,
  DocumentDuplicateIcon,
  InformationCircleIcon,
  ClockIcon,
  ShieldCheckIcon,
  Squares2X2Icon,
} from "@heroicons/react/24/outline";
import { useEffect } from "react";
import type { Dispatch, RefObject, SetStateAction } from "react";
import type { NavItem } from "@/components/layout/navSections";
import type { NormalizedDevice } from "@/hooks/useDevices";
import { terminalLabel, type TerminalSession } from "@/stores/terminalStore";
import { formatRelative } from "@/utils/date";
import { buildSshid } from "@/utils/sshid";

/**
 * The tone of a badge on a palette row — device status, mostly, where green is online and yellow
 * is pending.
 */
export type BadgeVariant = "green" | "yellow" | "red" | "muted";

/**
 * One row of the command palette. onSelect is what Enter runs; a row with a drill-in opens
 * another list instead of acting, which is how a device leads to its own actions.
 */
export interface CommandItem {
  id: string;
  label: string;
  sublabel?: string;
  section: string;
  icon: React.ReactNode;
  badge?: { text: string; variant: BadgeVariant };
  onSelect: () => void;
  onDrillIn?: () => void;
  disabled?: boolean;
}

/** Banner feedback: an assertive error (offline/permission, drives the shake)
 *  or a polite success (e.g. a copy confirmation). */
export type Feedback = { kind: "error" | "success"; text: string };

/**
 * The id of the palette listbox, referenced by the input's aria-controls so the two are wired
 * together for a screen reader.
 */
export const LISTBOX_ID = "cmdk-listbox";
/**
 * The DOM id for a row, so the input can point aria-activedescendant at whichever is focused.
 */
export const optionId = (itemId: string) => `cmdk-opt-${itemId}`;

/**
 * Shown when a user without device:connect tries to connect or restore. It mirrors the Devices
 * page, which gates the whole Connect button behind the same permission, so the palette and the
 * page refuse for the same stated reason.
 */
export const NO_CONNECT_PERMISSION =
  "You don't have permission to connect to devices";

/**
 * The icons the palette draws, by name. Kept in one place so a row names an icon rather than
 * importing one, and the palette stays visually consistent.
 */
export const icons = {
  search: <MagnifyingGlassIcon className="w-5 h-5" />,
  command: <ChevronRightIcon className="w-5 h-5" />,
  devices: <CpuChipIcon className="w-4 h-4" />,
  add: <PlusIcon className="w-4 h-4" />,
  terminal: <ChevronDoubleRightIcon className="w-4 h-4" />,
  connect: <ChevronDoubleRightIcon className="w-4 h-4" />,
  recent: <ClockIcon className="w-4 h-4" />,
  copy: <DocumentDuplicateIcon className="w-4 h-4" />,
  details: <InformationCircleIcon className="w-4 h-4" />,
  logout: <ArrowRightStartOnRectangleIcon className="w-4 h-4" />,
  namespace: <Squares2X2Icon className="w-4 h-4" />,
  admin: <ShieldCheckIcon className="w-4 h-4" />,
};

/**
 * Whether a query matches, by substring first and then by subsequence — so "dvpr" finds
 * "device-prod". Deliberately loose: the palette ranks after it, and a missed match is worse
 * than a loose one.
 */
export function fuzzyMatch(query: string, text: string): boolean {
  const q = query.toLowerCase();
  const t = text.toLowerCase();
  if (t.includes(q)) return true;
  let qi = 0;
  for (let ti = 0; ti < t.length && qi < q.length; ti++) {
    if (t[ti] === q[qi]) qi++;
  }
  return qi === q.length;
}

/**
 * The default, connection-first view. Open terminal sessions lead, so restoring one is the
 * shortest path; then recently connected devices; then every other device, A to Z, without
 * repeating a recent one. A device or recent row both connects and offers
 * a drill-in to the action menu, which is why the two are one row rather than two.
 */
export function buildConnectionItems(deps: {
  devices: NormalizedDevice[];
  terminalSessions: TerminalSession[];
  recentDevices: { device: NormalizedDevice; connectedAt: string }[];
  canConnect: boolean;
  connectOrRestore: (
    uid: string,
    name: string,
    online: boolean,
    rowId: string,
  ) => void;
  restoreTerminal: (session: TerminalSession) => void;
  rejectRow: (rowId: string, message: string) => void;
  enterDrillIn: (uid: string) => void;
  close: () => void;
}): CommandItem[] {
  const {
    devices,
    terminalSessions,
    recentDevices,
    canConnect,
    connectOrRestore,
    restoreTerminal,
    rejectRow,
    enterDrillIn,
    close,
  } = deps;
  const list: CommandItem[] = [];

  const deviceRow = (
    d: NormalizedDevice,
    overrides: {
      id: string;
      section: string;
      sublabel: string;
      icon: React.ReactNode;
    },
  ): CommandItem => ({
    id: overrides.id,
    label: d.name,
    sublabel: overrides.sublabel,
    section: overrides.section,
    icon: overrides.icon,
    badge: d.online
      ? { text: "Online", variant: "green" }
      : { text: "Offline", variant: "muted" },
    onSelect: () => connectOrRestore(d.uid, d.name, d.online, overrides.id),
    onDrillIn: () => enterDrillIn(d.uid),
  });

  terminalSessions.forEach((s) => {
    const statusLabel =
      s.connectionStatus === "connected"
        ? "Connected"
        : s.connectionStatus === "connecting"
          ? "Connecting"
          : "Disconnected";
    const statusVariant: BadgeVariant =
      s.connectionStatus === "connected"
        ? "green"
        : s.connectionStatus === "connecting"
          ? "yellow"
          : "red";
    list.push({
      id: `term-${s.id}`,
      label: s.container
        ? `${terminalLabel(s)} on ${s.deviceName}`
        : `${s.username}@${s.deviceName}`,
      sublabel: s.state === "minimized" ? "Minimized" : undefined,
      section: "Terminal Sessions",
      icon: icons.terminal,
      badge: { text: statusLabel, variant: statusVariant },
      onSelect: () => {
        if (!canConnect) {
          rejectRow(`term-${s.id}`, NO_CONNECT_PERMISSION);
          return;
        }
        close();
        restoreTerminal(s);
      },
    });
  });

  recentDevices.forEach(({ device, connectedAt }) => {
    list.push(
      deviceRow(device, {
        id: `recent-${device.uid}`,
        section: "Recent",
        sublabel: formatRelative(connectedAt),
        icon: icons.recent,
      }),
    );
  });

  const recentUids = new Set(recentDevices.map(({ device }) => device.uid));
  const otherDevices = devices
    .filter((d) => !recentUids.has(d.uid))
    .sort((a, b) => a.name.localeCompare(b.name));
  otherDevices.forEach((d) => {
    list.push(
      deviceRow(d, {
        id: `device-${d.uid}`,
        section: "Devices",
        sublabel: d.identity?.mac ?? d.uid.slice(0, 12),
        icon: icons.devices,
      }),
    );
  });

  return list;
}

function orderNamespaces<T extends { tenant_id: string; name: string }>(
  namespaces: T[],
  currentTenant: string | null,
  openTabTenants: string[],
): T[] {
  const rank = (tenant: string) => {
    if (tenant === currentTenant) return -1;
    const tab = openTabTenants.indexOf(tenant);
    return tab === -1 ? openTabTenants.length : tab;
  };
  return [...namespaces].sort(
    (a, b) =>
      rank(a.tenant_id) - rank(b.tenant_id) || a.name.localeCompare(b.name),
  );
}

/**
 * The new-tab picker's rows: the current namespace, labelled, then the others open as tabs in
 * strip order, then the rest A to Z, then the actions. "Connect to a device" and "Resume a
 * terminal" show only when showTerminalActions is set, "Create namespace" only when
 * canCreateNamespace is, and "Admin Console" only when showAdmin is.
 */
export function buildNewTabItems(deps: {
  namespaces: { tenant_id: string; name: string }[];
  currentTenant: string | null;
  openTabTenants: string[];
  showTerminalActions: boolean;
  showAdmin: boolean;
  canCreateNamespace: boolean;
  openNamespace: (tenant: string, name: string) => void;
  connect: () => void;
  resume: () => void;
  openAdmin: () => void;
  createNamespace: () => void;
}): CommandItem[] {
  const {
    namespaces,
    currentTenant,
    openTabTenants,
    showTerminalActions,
    showAdmin,
    canCreateNamespace,
    openNamespace,
    connect,
    resume,
    openAdmin,
    createNamespace,
  } = deps;
  const list: CommandItem[] = orderNamespaces(
    namespaces,
    currentTenant,
    openTabTenants,
  ).map((ns) => ({
    id: `ns-${ns.tenant_id}`,
    label: ns.name,
    sublabel: ns.tenant_id === currentTenant ? "Current" : undefined,
    section: "Namespaces",
    icon: icons.namespace,
    onSelect: () => openNamespace(ns.tenant_id, ns.name),
  }));
  if (showTerminalActions) {
    list.push({
      id: "tab-connect",
      label: "Connect to a device",
      section: "Actions",
      icon: icons.connect,
      onSelect: connect,
    });
    list.push({
      id: "tab-resume",
      label: "Resume a terminal",
      section: "Actions",
      icon: icons.recent,
      onSelect: resume,
    });
  }
  if (canCreateNamespace) {
    list.push({
      id: "tab-create-namespace",
      label: "Create namespace",
      section: "Actions",
      icon: icons.add,
      onSelect: createNamespace,
    });
  }
  if (showAdmin) {
    list.push({
      id: "tab-admin",
      label: "Admin Console",
      sublabel: "Instance-wide",
      section: "Actions",
      icon: icons.admin,
      onSelect: openAdmin,
    });
  }
  return list;
}

/**
 * The pages command mode offers, one row per link: the namespace's sidebar, or the admin console's
 * while the palette is opened from the admin area.
 */
export function buildPageItems(deps: {
  links: NavItem[];
  go: (path: string) => void;
}): CommandItem[] {
  return deps.links.map((link) => ({
    id: `page-${link.to}`,
    label: link.label,
    sublabel: link.to,
    section: "Navigation",
    icon: <link.icon className="w-4 h-4" />,
    onSelect: () => deps.go(link.to),
  }));
}

/**
 * Command mode, entered with a ">" prefix: the pages, then the actions, rather than devices.
 * canAddDevice offers adding a device, which the admin console has no use for; canClaimDevice
 * offers claiming one, which only a new namespace has.
 */
export function buildCommandItems(deps: {
  go: (path: string) => void;
  onLogout: () => void;
  pages: CommandItem[];
  canAddDevice: boolean;
  canClaimDevice: boolean;
}): CommandItem[] {
  const { go, onLogout, pages, canAddDevice, canClaimDevice } = deps;
  const list: CommandItem[] = [...pages];

  if (canAddDevice) {
    list.push({
      id: "action-add-device",
      label: "Add Device",
      sublabel: "/devices/add",
      section: "Actions",
      icon: icons.add,
      onSelect: () => go("/devices/add"),
    });
  }

  if (canClaimDevice) {
    list.push({
      id: "action-claim-device",
      label: "Claim a Device",
      sublabel: "/accept-device",
      section: "Actions",
      icon: icons.add,
      onSelect: () => go("/accept-device"),
    });
  }

  list.push({
    id: "action-logout",
    label: "Logout",
    section: "Actions",
    icon: icons.logout,
    onSelect: onLogout,
  });

  return list;
}

/**
 * The drill-in view: what can be done to the focused device. The section header doubles as the
 * breadcrumb back out. Copy and View are ungated, as they are on the Devices page; Connect goes
 * through connectOrRestore so it keeps the permission and offline guards rather than repeating
 * them here.
 */
export function buildDeviceActionItems(deps: {
  drillDevice: NormalizedDevice | null;
  nsName: string;
  canConnect: boolean;
  hasOpenSession: boolean;
  connectOrRestore: (
    uid: string,
    name: string,
    online: boolean,
    rowId: string,
  ) => void;
  copyAction: (value: string, label: string) => void;
  go: (path: string) => void;
}): CommandItem[] {
  const {
    drillDevice,
    nsName,
    canConnect,
    hasOpenSession,
    connectOrRestore,
    copyAction,
    go,
  } = deps;
  if (!drillDevice) return [];
  const { uid, name, online } = drillDevice;
  const sshid = nsName ? buildSshid(nsName, name) : uid;
  const sshCommand = `ssh <login>@${sshid}`;
  const connectDisabled = !canConnect || (!online && !hasOpenSession);
  return [
    {
      id: "act-connect",
      label: "Connect",
      sublabel: canConnect ? undefined : "Requires connect permission",
      section: name,
      icon: icons.connect,
      badge: online
        ? { text: "Online", variant: "green" }
        : { text: "Offline", variant: "muted" },
      onSelect: () => connectOrRestore(uid, name, online, "act-connect"),
      disabled: connectDisabled,
    },
    {
      id: "act-copy-sshid",
      label: "Copy SSHID",
      sublabel: sshid,
      section: name,
      icon: icons.copy,
      onSelect: () => copyAction(sshid, "SSHID"),
    },
    {
      id: "act-copy-ssh",
      label: "Copy ssh command",
      sublabel: sshCommand,
      section: name,
      icon: icons.copy,
      onSelect: () => copyAction(sshCommand, "ssh command"),
    },
    {
      id: "act-details",
      label: "View details",
      sublabel: `/devices/${uid}`,
      section: name,
      icon: icons.details,
      onSelect: () => go(`/devices/${uid}`),
    },
  ];
}

/**
 * Handles the keys every palette listbox shares while focus stays in its input: ArrowUp and
 * ArrowDown wrap, Home and End jump to either end, and Enter runs the row at safeIndex unless it
 * is disabled. safeIndex is the highlight already clamped to items, -1 when the list is empty.
 * Returns whether it handled the key, so a caller can layer its own keys on top.
 */
export function handleListboxKey(
  e: React.KeyboardEvent<HTMLInputElement>,
  items: CommandItem[],
  safeIndex: number,
  setActiveIndex: Dispatch<SetStateAction<number>>,
): boolean {
  const { length: len } = items;
  const move = (delta: number) =>
    setActiveIndex((prev) => (Math.min(prev, len - 1) + delta + len) % len);
  switch (e.key) {
    case "ArrowDown":
      e.preventDefault();
      if (len) move(1);
      return true;
    case "ArrowUp":
      e.preventDefault();
      if (len) move(-1);
      return true;
    case "Home":
      if (!len) return false;
      e.preventDefault();
      setActiveIndex(0);
      return true;
    case "End":
      if (!len) return false;
      e.preventDefault();
      setActiveIndex(len - 1);
      return true;
    case "Enter": {
      e.preventDefault();
      const active = safeIndex >= 0 ? items[safeIndex] : undefined;
      if (active && !active.disabled) active.onSelect();
      return true;
    }
    default:
      return false;
  }
}

/**
 * The highlighted row of a palette listbox: activeIndex clamped to items, so a shrinking filter
 * never leaves it past the end, and -1 with no activeItem when items is empty. The highlighted
 * row, marked data-active, is scrolled into view inside listRef whenever the highlight moves.
 */
export function useListboxHighlight<T>(
  items: T[],
  activeIndex: number,
  listRef: RefObject<HTMLElement | null>,
) {
  const safeIndex = items.length ? Math.min(activeIndex, items.length - 1) : -1;
  useEffect(() => {
    listRef.current
      ?.querySelector("[data-active=true]")
      ?.scrollIntoView({ block: "nearest" });
  }, [safeIndex, listRef]);
  return {
    safeIndex,
    activeItem: safeIndex >= 0 ? items[safeIndex] : undefined,
  };
}

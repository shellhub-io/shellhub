import { format, isSameDay } from "date-fns";
import type { Device, Session } from "@/client";
import type { KeptTerminal } from "@/hooks/useResumeTerminal";
import type { ConnectionStatus, TerminalSession } from "@/stores/terminalStore";
import { formatRelative } from "@/utils/date";
import { sessionType } from "@/utils/session";
import type { MarkState } from "./Mark";

/**
 * The greeting for an hour of the day, from 0 to 23.
 */
export function greeting(hour: number): string {
  if (hour < 5) return "Good evening";
  if (hour < 12) return "Good morning";
  if (hour < 18) return "Good afternoon";
  return "Good evening";
}

/**
 * How many of the accepted devices are online, as a sentence.
 */
export function fleetSentence(accepted: number, online: number): string {
  if (accepted === 0) return "There are no devices here yet.";
  if (accepted === 1)
    return online > 0 ? "Your device is online." : "Your device is offline.";
  if (online >= accepted) return `All ${accepted} devices are online.`;
  if (online === 0) return `All ${accepted} devices are offline.`;
  return `${online} of ${accepted} devices are online.`;
}

const DID: Record<string, string> = {
  shell: "opened a terminal on",
  exec: "ran a command on",
  sftp: "transferred files on",
};

/**
 * What a session did, as the words between who did it and the device: "opened a terminal on". A
 * session that never authenticated only tried to sign in.
 */
export function sessionDeed(session: Session): string {
  if (!session.authenticated) return "tried to sign in to";
  return DID[sessionType(session)?.label ?? ""] ?? "connected to";
}

/**
 * What a list says of a session that never authenticated.
 */
export const DID_NOT_GET_IN = "Did not get in.";

const SECOND = 1000;
const MINUTE = 60 * SECOND;

/**
 * A length of time as someone would say it: seconds under a minute, and never less than one, then
 * whole minutes, then hours and minutes. For a list, where the seconds of a long session are noise.
 */
export function roughLength(ms: number): string {
  if (ms < MINUTE) return `${Math.max(1, Math.floor(ms / SECOND))} sec`;
  const minutes = Math.round(ms / MINUTE);
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  return [hours && `${hours} h`, rest && `${rest} min`]
    .filter(Boolean)
    .join(" ");
}

/**
 * How long a session has run, roughly: to now while it is open, and to when it was last seen after.
 */
export function sessionLength({
  active,
  started_at,
  last_seen,
}: Session): string {
  const end = active ? Date.now() : new Date(last_seen).getTime();
  return roughLength(end - new Date(started_at).getTime());
}

/**
 * The same as a sentence of its own. Empty for a session that never authenticated.
 */
export function sessionSpan(session: Session): string {
  if (!session.authenticated) return "";
  const length = sessionLength(session);
  return session.active ? `Open for ${length}` : `Lasted ${length}`;
}

/**
 * How a session went: on while it is open, done once it ended and bad when it never authenticated.
 */
export function sessionState({ authenticated, active }: Session): MarkState {
  if (!authenticated) return "bad";
  return active ? "on" : "done";
}

/**
 * Whether a device is reachable, in words: online, or when it was last seen.
 */
export function presence(device: Pick<Device, "online" | "last_seen">): string {
  if (device.online) return "Online";
  return device.last_seen
    ? `Last seen ${formatRelative(device.last_seen)}`
    : "Never connected";
}

/**
 * The time of a step of a session, to the second, with the day when it is not the one it started on.
 */
export function storyTime(at: string, startedAt: string): string {
  const time = new Date(at);
  return format(
    time,
    isSameDay(time, new Date(startedAt)) ? "HH:mm:ss" : "MMM d, HH:mm:ss",
  );
}

/**
 * The state of the dot beside an open terminal.
 */
export const WINDOW_DOT: Record<ConnectionStatus, "on" | "wait" | "bad"> = {
  connected: "on",
  connecting: "wait",
  disconnected: "bad",
};

type OpenTerminal = Pick<
  TerminalSession,
  "id" | "deviceUid" | "deviceName" | "username"
>;

/**
 * What an open terminal is called among the others: its device, with the login in front when another
 * one is open on the same device.
 */
export function windowLabel(
  terminal: OpenTerminal,
  open: OpenTerminal[],
): string {
  const shared = open.some(
    (other) =>
      other.id !== terminal.id && other.deviceUid === terminal.deviceUid,
  );
  return shared
    ? `${terminal.username}@${terminal.deviceName}`
    : terminal.deviceName;
}

/**
 * A terminal the server keeps, in the shape windowLabel compares.
 */
export function keptWindow(terminal: KeptTerminal): OpenTerminal {
  return {
    id: terminal.session,
    deviceUid: terminal.device,
    deviceName: terminal.device_name,
    username: terminal.username,
  };
}

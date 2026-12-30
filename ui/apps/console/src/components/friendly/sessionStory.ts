import type { Session } from "@/client";
import { sessionTerminals, sessionType } from "@/utils/session";
import type { MarkState } from "./Mark";
import { roughLength, sessionLength } from "./words";

type Event = NonNullable<NonNullable<Session["events"]>["items"]>[number];

/**
 * One thing that happened in a session. at is when, absent when the session does not say. code is a
 * command it ran or an address it reached, shown as typed. terminal is there for a step that opened
 * one: the seat its recording is kept under, its number when there were several, and how long it was
 * open, when that is known.
 */
export interface StoryStep {
  id: string;
  state: MarkState;
  text: string;
  at?: string;
  code?: string;
  terminal?: { seat: number; number?: number; length?: string };
}

const MOST_CHORES = 12;
const ENDINGS = new Set<string | undefined>(["exit-status", "exit-signal"]);

function textOf(data: unknown, field: string): string | undefined {
  if (typeof data !== "object" || data === null) return undefined;
  const value = (data as Record<string, unknown>)[field];
  return typeof value === "string" && value !== "" ? value : undefined;
}

function terminalSteps(session: Session, items: Event[]): StoryStep[] {
  const seats = sessionTerminals(session);
  const several = seats.length > 1;
  return seats.map((seat, index) => {
    const own = items.filter((event) => (event.seat ?? 0) === seat);
    const opened = own.find(({ type }) => type === "pty-req")?.timestamp;
    const closed = own
      .filter(({ type }) => ENDINGS.has(type))
      .at(-1)?.timestamp;
    const length =
      opened && closed
        ? roughLength(new Date(closed).getTime() - new Date(opened).getTime())
        : several
          ? undefined
          : sessionLength(session);
    const number = several ? index + 1 : undefined;
    return {
      id: `terminal-${seat}`,
      state: "off",
      text: several ? `Opened terminal ${number}` : "Opened a terminal",
      at: opened,
      terminal: { seat, number, length },
    };
  });
}

function choreSteps(session: Session, items: Event[]): StoryStep[] {
  const steps = items.flatMap((event, index): StoryStep[] => {
    const step = {
      id: `chore-${index}`,
      state: "off",
      at: event.timestamp,
    } as const;
    switch (event.type) {
      case "exec": {
        const code = textOf(event.data, "command");
        return [{ ...step, text: code ? "Ran" : "Ran a command", code }];
      }
      case "subsystem":
        return [{ ...step, text: "Transferred files" }];
      case "direct-tcpip":
        return [{ ...step, text: "Forwarded a port" }];
      case "auth-agent-req@openssh.com":
        return [{ ...step, text: "Shared its SSH agent with the device" }];
      default:
        return [];
    }
  });
  if (items.length === 0) {
    const kind = sessionType(session)?.label;
    if (kind === "exec")
      return [{ id: "chore", state: "off", text: "Ran a command" }];
    if (kind === "sftp")
      return [{ id: "chore", state: "off", text: "Transferred files" }];
  }
  const rest = steps.length - MOST_CHORES;
  if (rest <= 0) return steps;
  const shown = steps.slice(0, MOST_CHORES);
  return [
    ...shown,
    {
      id: "rest",
      state: "off",
      text: `And ${rest} more`,
      at: shown.at(-1)?.at,
    },
  ];
}

const timeOf = (step: StoryStep) =>
  step.at ? new Date(step.at).getTime() : Infinity;

/**
 * What happened in a session, oldest first, from signing in to leaving. The times and the commands
 * are there only when the session carries its timeline, which the server sends to those who may
 * replay recordings. A terminal is always listed, and past a dozen other steps the rest are counted.
 */
export function sessionStory(session: Session): StoryStep[] {
  const { authenticated, active, ip_address, username, started_at } = session;
  if (!authenticated)
    return [
      {
        id: "auth",
        state: "bad",
        text: `Was not let in as ${username}, from ${ip_address}`,
        at: started_at,
      },
    ];

  const items = session.events?.items ?? [];
  const work = [
    ...terminalSteps(session, items),
    ...choreSteps(session, items),
  ].sort((a, b) => timeOf(a) - timeOf(b) || 0);
  return [
    {
      id: "auth",
      state: "done",
      text: `Signed in as ${username}, from ${ip_address}`,
      at: started_at,
    },
    ...work,
    active
      ? { id: "end", state: "on", text: "Still open" }
      : { id: "end", state: "off", text: "Left", at: session.last_seen },
  ];
}

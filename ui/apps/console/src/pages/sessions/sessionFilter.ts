import { addDays, format } from "date-fns";
import {
  operatorFilter,
  propertyFilter,
  toBase64Json,
} from "@/utils/encoding";

/** The values each choice filter of the session list takes in the URL, where "" is "any". */
export const SESSION_FILTER_CHOICES = {
  status: ["", "active", "closed"],
  auth: ["", "accepted", "failed"],
  recorded: ["", "yes", "no"],
  started: ["", "24h", "7d", "30d", "custom"],
} as const;

/** One of the values the choice filter K takes. */
export type Choice<K extends keyof typeof SESSION_FILTER_CHOICES> =
  (typeof SESSION_FILTER_CHOICES)[K][number];

/**
 * The session list's filters as the page keeps them in its URL. An empty string is "any". search
 * is the exact login on the device; from and to are local calendar days, `YYYY-MM-DD`, read only
 * when started is "custom".
 */
export type SessionFilterParams = {
  search: string;
  status: Choice<"status">;
  auth: Choice<"auth">;
  recorded: Choice<"recorded">;
  started: Choice<"started">;
  from: string;
  to: string;
};

/** Everything the Sessions page keeps in its URL: the filters and the page of results shown. */
export type SessionListParams = SessionFilterParams & { page: number };

/**
 * The longest login the session list can filter by: the length of a session's username, which
 * also keeps any login within the API's 256-byte limit on a filter value.
 */
export const SESSION_LOGIN_MAX_LENGTH = 64;

/** Every filter at "any": the full session list. */
export const NO_SESSION_FILTERS: SessionFilterParams = {
  search: "",
  status: "",
  auth: "",
  recorded: "",
  started: "",
  from: "",
  to: "",
};

const PRESET_MS = { "24h": 86_400_000, "7d": 604_800_000, "30d": 2_592_000_000 } as const;

const LAST_RFC3339_INSTANT = Date.UTC(9999, 11, 31, 23, 59, 59, 999);

function parseLocalDay(day: string): Date | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(day);
  if (!match) return null;

  const [, year, month, date] = match.map(Number);
  const parsed = new Date(year, month - 1, date);

  return parsed.getFullYear() === year &&
    parsed.getMonth() === month - 1 &&
    parsed.getDate() === date
    ? parsed
    : null;
}

/**
 * formatLocalDay writes a local day as the `YYYY-MM-DD` that from and to hold, which getCustomDays
 * reads back.
 */
export function formatLocalDay(day: Date): string {
  return format(day, "yyyy-MM-dd");
}

/**
 * getCustomDays reads the custom range's days as local midnights, earliest first, so a link may
 * give them in either order. A day that is not a real `YYYY-MM-DD` date from year 100 on is null,
 * and the range is then open on that end.
 */
export function getCustomDays({ from, to }: Pick<SessionFilterParams, "from" | "to">): {
  first: Date | null;
  last: Date | null;
} {
  const fromDay = parseLocalDay(from);
  const toDay = parseLocalDay(to);
  return fromDay && toDay && fromDay > toDay
    ? { first: toDay, last: fromDay }
    : { first: fromDay, last: toDay };
}

function getStartedBounds(
  { started, from, to }: SessionFilterParams,
  now: number,
): { after: string | null; before: string | null } {
  if (started === "custom") {
    const { first, last } = getCustomDays({ from, to });
    const lastEnd = last ? addDays(last, 1).getTime() : null;
    return {
      after: first
        ? new Date(first.getTime() - 1).toISOString().replace(/Z$/, "999Z")
        : null,
      before:
        lastEnd !== null && lastEnd <= LAST_RFC3339_INSTANT
          ? new Date(lastEnd).toISOString()
          : null,
    };
  }

  if (started === "") return { after: null, before: null };

  return { after: new Date(now - PRESET_MS[started]).toISOString(), before: null };
}

/**
 * Reports whether any filter the member set is on: the trimmed login, a choice other than "any",
 * with recorded counting only when paid. Custom range counts even before its days are picked, and
 * from and to never count on their own.
 */
export function hasSessionFilters(
  params: SessionFilterParams,
  { paid }: { paid: boolean },
): boolean {
  return !!(
    params.search.trim() ||
    params.status ||
    params.auth ||
    (paid && params.recorded) ||
    params.started
  );
}

/**
 * Builds the session list filter the API expects from the page's filters, or undefined when no
 * condition is left to send. A preset start counts back from now. A custom range covers both whole
 * local days, in either order; an empty day, one that is not a real `YYYY-MM-DD` date from year
 * 100 on, or one whose bound falls after year 9999 leaves that side open, and from and to are dropped unless started is "custom". recorded
 * is dropped unless paid. Every condition must hold, and the result is at most 7 nodes.
 */
export function buildSessionFilter(
  params: SessionFilterParams,
  { paid, now }: { paid: boolean; now: number },
): string | undefined {
  const { after, before } = getStartedBounds(params, now);

  const conditions = [
    params.search && propertyFilter("username", "eq", params.search),
    params.status && propertyFilter("active", "bool", params.status === "active"),
    params.auth && propertyFilter("authenticated", "bool", params.auth === "accepted"),
    paid &&
      params.recorded &&
      propertyFilter("recorded", "bool", params.recorded === "yes"),
    after !== null && propertyFilter("started_at", "gt", after),
    before !== null && propertyFilter("started_at", "lt", before),
  ].filter((condition) => !!condition);

  if (conditions.length === 0) return undefined;

  const [first, ...rest] = conditions;

  return toBase64Json(
    rest.length > 0 ? [first, operatorFilter("and"), ...rest] : [first],
  );
}

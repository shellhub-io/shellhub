import { isSdkError } from "@/api/errors";

const PACE_MS = 100;
const FIRST_WAIT_MS = 2000;
const LONGEST_WAIT_MS = 60_000;
const MOST_WAITS = 5;

function waitAsked(error: unknown, waits: number): number {
  const asked = isSdkError(error)
    ? Number(error.headers?.get("Retry-After") ?? NaN) * 1000
    : NaN;
  const wait = asked > 0 ? asked : FIRST_WAIT_MS * 2 ** waits;
  return Math.min(wait, LONGEST_WAIT_MS);
}

/**
 * Whether the server refused a request for coming too soon after others.
 */
export function isTooSoon(error: unknown): boolean {
  return isSdkError(error) && error.status === 429;
}

function pause(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    if (signal.aborted) {
      resolve();
      return;
    }
    const timer = setTimeout(resolve, ms);
    signal.addEventListener("abort", () => {
      clearTimeout(timer);
      resolve();
    });
  });
}

/**
 * Runs a request for each item, one at a time and at most ten a second, so that a proxy in front of
 * the server does not take them for abuse, and returns the items it did not get to. A request refused
 * with a 429 is sent again after the time Retry-After asks for, or after a wait that doubles each
 * time, up to five times. onFailure gets any other failure and a 429 past those waits, and returns
 * true to stop there. Aborting signal stops before the next request, or during a wait, without
 * calling onFailure. onProgress gets how many items were dealt with.
 */
export async function inTurn<T>(
  items: T[],
  {
    send,
    onFailure,
    onProgress,
    signal,
  }: {
    send: (item: T) => Promise<unknown>;
    onFailure: (item: T, error: unknown) => boolean;
    onProgress: (count: number) => void;
    signal: AbortSignal;
  },
): Promise<T[]> {
  let index = 0;
  let waits = 0;
  while (index < items.length && !signal.aborted) {
    const started = Date.now();
    try {
      await send(items[index]);
    } catch (error) {
      if (isTooSoon(error) && waits < MOST_WAITS) {
        await pause(waitAsked(error, waits), signal);
        waits += 1;
        continue;
      }
      if (onFailure(items[index], error)) return items.slice(index + 1);
    }
    index += 1;
    waits = 0;
    onProgress(index);
    if (index < items.length)
      await pause(PACE_MS - (Date.now() - started), signal);
  }
  return items.slice(index);
}

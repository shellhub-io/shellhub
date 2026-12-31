import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { inTurn } from "../inTurn";

const tooSoon = (retryAfter?: string) =>
  Object.assign(new Error("too many requests"), {
    status: 429,
    headers: new Headers(retryAfter ? { "Retry-After": retryAfter } : {}),
  });

function run(
  send: (item: string) => Promise<unknown>,
  signal = new AbortController().signal,
) {
  const failed: string[] = [];
  const rest = inTurn(["a", "b", "c"], {
    send,
    signal,
    onProgress: () => {},
    onFailure: (item) => {
      failed.push(item);
      return false;
    },
  });
  return { rest, failed };
}

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

describe("inTurn", () => {
  it("waits as long as the server asks and sends the same item again", async () => {
    const send = vi
      .fn<(item: string) => Promise<unknown>>()
      .mockResolvedValue(undefined)
      .mockRejectedValueOnce(tooSoon("7"));
    const { rest, failed } = run(send);

    await vi.advanceTimersByTimeAsync(6900);
    expect(send).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(150);
    expect(send).toHaveBeenCalledTimes(2);
    await vi.runAllTimersAsync();

    expect(await rest).toEqual([]);
    expect(send.mock.calls.flat()).toEqual(["a", "a", "b", "c"]);
    expect(failed).toEqual([]);
  });

  it("sends at most ten requests a second", async () => {
    const send = vi
      .fn<(item: string) => Promise<unknown>>()
      .mockResolvedValue(undefined);
    const { rest } = run(send);

    await vi.advanceTimersByTimeAsync(99);
    expect(send).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    expect(send).toHaveBeenCalledTimes(2);

    await vi.runAllTimersAsync();
    expect(await rest).toEqual([]);
  });

  it("gives an item up when the server keeps refusing", async () => {
    const { rest, failed } = run((item) =>
      item === "a" ? Promise.reject(tooSoon()) : Promise.resolve(undefined),
    );

    await vi.runAllTimersAsync();

    expect(await rest).toEqual([]);
    expect(failed).toEqual(["a"]);
  });

  it("returns what it did not get to when stopped during a wait", async () => {
    const stop = new AbortController();
    const { rest, failed } = run(
      (item) =>
        item === "b" ? Promise.reject(tooSoon()) : Promise.resolve(undefined),
      stop.signal,
    );
    await vi.advanceTimersByTimeAsync(300);

    stop.abort();

    expect(await rest).toEqual(["b", "c"]);
    expect(failed).toEqual([]);
  });
});

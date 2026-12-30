import { describe, expect, it } from "vitest";
import type { Session } from "@/client";
import { mockSession } from "@/tests/factories";
import { sessionStory } from "../sessionStory";

type Items = NonNullable<NonNullable<Session["events"]>["items"]>;

const at = (second: number) =>
  new Date(Date.UTC(2024, 0, 1, 0, 0, second)).toISOString();

const story = (overrides: Partial<Session>) =>
  sessionStory(mockSession({ ip_address: "10.0.0.7", ...overrides }));

const told = (overrides: Partial<Session>) =>
  story(overrides).map(({ text, code }) => (code ? `${text} ${code}` : text));

const withItems = (items: Items): Partial<Session> => ({
  events: { types: [], first: "exec", items },
});

describe("sessionStory", () => {
  it("stops at the door for a session that never got in", () => {
    expect(told({ authenticated: false })).toEqual([
      "Was not let in as root, from 10.0.0.7",
    ]);
  });

  it("tells each step in the order and at the time it happened", () => {
    const steps = story(
      withItems([
        { type: "pty-req", seat: 0, timestamp: at(1) },
        { type: "pty-req", seat: 1, timestamp: at(30) },
        {
          type: "exec",
          seat: 2,
          timestamp: at(20),
          data: { command: "df -h" },
        },
      ]),
    ).slice(1, -1);

    expect(steps.map(({ text }) => text)).toEqual([
      "Opened terminal 1",
      "Ran",
      "Opened terminal 2",
    ]);
    expect(steps.map((step) => step.at)).toEqual([at(1), at(20), at(30)]);
  });

  it("measures each terminal from opening to its own exit", () => {
    const steps = story(
      withItems([
        { type: "pty-req", seat: 0, timestamp: at(0) },
        { type: "pty-req", seat: 3, timestamp: at(10) },
        { type: "exit-status", seat: 0, timestamp: at(12) },
      ]),
    );
    expect(steps.map(({ terminal }) => terminal).filter(Boolean)).toEqual([
      { seat: 0, number: 1, length: "12 sec" },
      { seat: 3, number: 2, length: undefined },
    ]);
  });

  it.each([
    { payload: undefined },
    { payload: "" },
    { payload: { command: 7 } },
  ])("says only that a command ran for the payload $payload", ({ payload }) => {
    expect(told(withItems([{ type: "exec", data: payload }]))).toContain(
      "Ran a command",
    );
  });

  it("still offers the terminal when the session carries no timeline", () => {
    const steps = story({ events: { types: ["pty-req"], first: "pty-req" } });
    expect(steps[1]).toMatchObject({
      text: "Opened a terminal",
      terminal: { seat: 0 },
    });
  });

  it("counts the rest of a session that ran hundreds of commands", () => {
    const steps = told(
      withItems(
        Array.from({ length: 200 }, (_, seat) => ({
          type: "exec",
          seat,
          timestamp: at(seat),
          data: { command: "true" },
        })),
      ),
    );
    expect(steps).toHaveLength(15);
    expect(steps).toContain("And 188 more");
  });

  it("does not say an open session left", () => {
    expect(told({ active: true }).at(-1)).toBe("Still open");
  });
});

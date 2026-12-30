import { describe, expect, it } from "vitest";
import { mockSession } from "@/tests/factories";
import { fleetSentence, greeting, sessionDeed, roughLength } from "../words";

describe("greeting", () => {
  it.each([
    [0, "Good evening"],
    [5, "Good morning"],
    [12, "Good afternoon"],
    [18, "Good evening"],
  ])("at %i says %s", (hour, words) => {
    expect(greeting(hour)).toBe(words);
  });
});

describe("fleetSentence", () => {
  it.each([
    [0, 0, "There are no devices here yet."],
    [1, 1, "Your device is online."],
    [1, 0, "Your device is offline."],
    [3, 3, "All 3 devices are online."],
    [3, 0, "All 3 devices are offline."],
    [3, 2, "2 of 3 devices are online."],
  ])("with %i devices and %i online says %s", (accepted, online, words) => {
    expect(fleetSentence(accepted, online)).toBe(words);
  });
});

describe("sessionDeed", () => {
  it.each([
    ["pty-req", "opened a terminal on"],
    ["exec", "ran a command on"],
    ["subsystem", "transferred files on"],
    [undefined, "connected to"],
  ] as const)("tells a session that began with %s", (first, words) => {
    const session = mockSession({ events: { types: [], seats: [], first } });
    expect(sessionDeed(session)).toBe(words);
  });

  it("does not claim a session that never authenticated got in", () => {
    expect(sessionDeed(mockSession({ authenticated: false }))).toBe(
      "tried to sign in to",
    );
  });
});

describe("roughLength", () => {
  it.each([
    [400, "1 sec"],
    [3_000, "3 sec"],
    [59_900, "59 sec"],
    [60_000, "1 min"],
    [95_000, "2 min"],
    [3_599_000, "1 h"],
    [5_400_000, "1 h 30 min"],
    [90_000_000, "25 h"],
  ])("says %i ms as %s", (ms, said) => {
    expect(roughLength(ms)).toBe(said);
  });
});

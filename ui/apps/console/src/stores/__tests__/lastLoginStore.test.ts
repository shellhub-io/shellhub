import { beforeEach, describe, expect, it } from "vitest";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { knownLogins, useLastLoginStore } from "../lastLoginStore";
import { useTerminalStore } from "../terminalStore";

const { remember } = useLastLoginStore.getState();

function openTerminal(username: string) {
  useTerminalStore.getState().open({
    deviceUid: "dev-1",
    deviceName: "edge-1",
    username,
    password: "",
  });
  return useTerminalStore.getState().sessions[0].id;
}

beforeEach(() => {
  seedAuthStore({ userId: "ana" });
  useLastLoginStore.setState({ logins: {} });
  useTerminalStore.setState({ sessions: [], reconnectTarget: null });
});

describe("knownLogins", () => {
  it("holds the login that got in, not the one that was tried", () => {
    const id = openTerminal("deploy");
    useTerminalStore.getState().setConnectionStatus(id, "connected");
    expect(knownLogins("dev-1")).toEqual([]);

    useTerminalStore.getState().setSessionUid(id, "session-1");
    expect(knownLogins("dev-1")).toEqual(["deploy"]);
  });

  it("puts the last one first and keeps four", () => {
    for (const login of ["a", "b", "c", "d", "e", "c"])
      remember("dev-1", login);
    expect(knownLogins("dev-1")).toEqual(["c", "e", "d", "b"]);
  });

  it("is each user's own on a shared browser", () => {
    remember("dev-1", "root");
    seedAuthStore({ userId: "bruno" });
    expect(knownLogins("dev-1")).toEqual([]);
  });

  it("forgets the device used longest ago once it holds two hundred", () => {
    for (let n = 0; n < 200; n += 1) remember(`dev-${n}`, "root");
    remember("dev-0", "root");
    remember("new", "root");
    expect(knownLogins("dev-0")).toEqual(["root"]);
    expect(knownLogins("dev-1")).toEqual([]);
  });
});

describe("askAgain", () => {
  it("closes a terminal that did not get in and asks with the reason", () => {
    const id = openTerminal("deploy");
    const problem = { message: "No access.", hints: [], links: [] };
    useTerminalStore.getState().askAgain(id, problem);

    const { sessions, reconnectTarget } = useTerminalStore.getState();
    expect(sessions).toHaveLength(0);
    expect(reconnectTarget).toMatchObject({ login: "deploy", problem });
  });
});

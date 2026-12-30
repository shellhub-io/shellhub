import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { Session } from "@/client";
import { mockSession } from "@/tests/factories";
import { createTestWrapper } from "@/tests/wrapper";
import SessionTable from "../SessionTable";
import { sessionSpan } from "../words";

function cellsOf(overrides: Partial<Session>) {
  render(
    <SessionTable
      sessions={[mockSession(overrides)]}
      principalName={() => "ana@test.com"}
      length={sessionSpan}
    />,
    { wrapper: createTestWrapper({ initialEntries: ["/sessions"] }) },
  );
  return within(screen.getAllByRole("row")[1]).getAllByRole("cell");
}

describe("SessionTable", () => {
  it("reads as a sentence across the columns and links to the session", () => {
    const [who, device, login] = cellsOf({
      uid: "s1",
      principal: { kind: "user", id: "ana" },
      ip_address: "10.0.0.7",
    });
    expect(
      within(who).getByRole("link", { name: "ana@test.com" }),
    ).toHaveAttribute("href", "/sessions/s1");
    expect(who).toHaveTextContent("from 10.0.0.7");
    expect(device).toHaveTextContent("opened a terminal on my-device");
    expect(login).toHaveTextContent("as root");
  });

  it("does not repeat the login of a session that has no principal", () => {
    const [who, , login] = cellsOf({ principal: undefined });
    expect(who).toHaveTextContent("root");
    expect(login).toBeEmptyDOMElement();
  });

  it("claims no duration for a session that never got in", () => {
    const [who, device, , when] = cellsOf({ authenticated: false });
    expect(who).toHaveTextContent("Did not get in.");
    expect(device).toHaveTextContent("tried to sign in to my-device");
    expect(when).not.toHaveTextContent("Lasted");
  });

  it("names the AI client and what it wanted", () => {
    const [who] = cellsOf({ client_name: "Claude", intent: "read the logs" });
    expect(who).toHaveTextContent("Through Claude: read the logs");
  });
});

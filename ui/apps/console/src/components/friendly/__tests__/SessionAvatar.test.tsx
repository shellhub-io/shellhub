import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { Session } from "@/client";
import { mockSession } from "@/tests/factories";
import SessionAvatar from "../SessionAvatar";

const LABELS = /^(A person|An AI agent|An automation)$/;

describe("SessionAvatar", () => {
  it.each<{ who: string; session: Partial<Session> }>([
    { who: "A person", session: { principal: { kind: "user", id: "ana" } } },
    {
      who: "An automation",
      session: { principal: { kind: "api-key", id: "ci" } },
    },
    {
      who: "An AI agent",
      session: {
        principal: { kind: "user", id: "ana" },
        client_name: "Claude",
        intent: "read the logs",
      },
    },
    {
      who: "An AI agent",
      session: {
        principal: { kind: "user", id: "ana" },
        client_name: "",
        intent: "read the logs",
      },
    },
  ])("tells $who apart", ({ who, session }) => {
    render(<SessionAvatar session={mockSession(session)} />);
    expect(screen.getByText(LABELS)).toHaveTextContent(who);
  });

  it("guesses nobody for a session that names no principal", () => {
    render(<SessionAvatar session={mockSession({ principal: undefined })} />);
    expect(screen.queryByText(LABELS)).not.toBeInTheDocument();
  });
});

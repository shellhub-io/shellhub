import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import Team from "../Team";

const DAY = 86_400_000;

const OWNER = {
  id: "me",
  name: "Ana",
  email: "ana@example.com",
  role: "owner",
  status: "accepted",
  added_at: "2026-01-02T00:00:00Z",
};

function invitation(id: string, expiresIn: number) {
  return {
    user: { id, email: `${id}@example.com` },
    role: "operator",
    status: "pending",
    invite_url: `https://example.com/${id}`,
    created_at: new Date(Date.now() - 8 * DAY).toISOString(),
    expires_at: new Date(Date.now() + expiresIn).toISOString(),
  };
}

let members: object[] = [];
let invitations: ReturnType<typeof invitation>[] = [];

function renderTeam() {
  render(<Team />, {
    wrapper: createTestWrapper({ initialEntries: ["/team"] }),
  });
  return userEvent.setup();
}

beforeEach(() => {
  members = [OWNER];
  invitations = [];
  seedAuthStore({ role: "owner", email: "ana@example.com" });
  server.use(
    http.get("*/api/namespaces/:tenant/members", () => jsonWithTotal(members)),
    http.get("*/api/namespaces/:tenant/invitations", () =>
      jsonWithTotal(invitations),
    ),
    http.delete("*/api/namespaces/:tenant/invitations/:id", ({ params }) => {
      invitations = invitations.filter(({ user }) => user.id !== params.id);
      return new HttpResponse(null, { status: 200 });
    }),
    ...defaultHandlers,
  );
});

describe("friendly Team", () => {
  it("asks someone alone in the namespace to invite others", async () => {
    renderTeam();

    expect(await screen.findByText("It is just you here")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Invite people" }),
    ).toBeInTheDocument();
  });

  it("says what each person can do", async () => {
    members = [
      OWNER,
      {
        ...OWNER,
        id: "bo",
        name: "Bo",
        email: "bo@example.com",
        role: "observer",
      },
    ];
    renderTeam();

    const row = await screen.findByRole("row", { name: /Bo/ });
    expect(row).toHaveTextContent(/Observer.*cannot connect/);
    expect(
      within(row).getByRole("button", { name: "Remove Bo" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Remove Ana" }),
    ).not.toBeInTheDocument();
  });

  it("offers an expired invitation again, and an open one its link", async () => {
    invitations = [invitation("open", 5 * DAY), invitation("late", -DAY)];
    renderTeam();

    const late = await screen.findByText("late@example.com");
    expect(late).toBeInTheDocument();
    expect(screen.getByText("Expired")).toBeInTheDocument();
    expect(screen.getByText("Pending")).toBeInTheDocument();
    expect(screen.getByText(/Link works until/)).toBeInTheDocument();
    expect(screen.getByText(/Link expired on/)).toBeInTheDocument();
    expect(
      screen.getAllByRole("button", { name: /^(Copy link|Invite again)$/ }),
    ).toHaveLength(2);
  });
});

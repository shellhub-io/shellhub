import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import { setEdition } from "@/tests/edition";
import { mockDevice } from "@/tests/factories";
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

const BO = {
  ...OWNER,
  id: "bo",
  name: "Bo",
  email: "bo@example.com",
  role: "observer",
};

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
  setEdition("community");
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

  it("says what each person can do, the user apart from the others", async () => {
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
      within(screen.getByRole("region", { name: "You" })).getByText("Owner"),
    ).toBeInTheDocument();
    expect(screen.queryByRole("row", { name: /Ana/ })).not.toBeInTheDocument();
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

  it("keeps someone unconfirmed among the invites, once, until they are ready", async () => {
    members = [
      OWNER,
      {
        ...OWNER,
        id: "cy",
        name: "Cy",
        email: "cy@example.com",
        role: "operator",
        status: "not-confirmed",
      },
    ];
    invitations = [invitation("cy", -DAY)];
    renderTeam();

    expect(await screen.findByText("Unconfirmed")).toBeInTheDocument();
    expect(screen.queryByText("Expired")).not.toBeInTheDocument();
    expect(screen.queryByRole("row", { name: /Cy/ })).not.toBeInTheDocument();
  });

  it("emails an unconfirmed person again, then makes the next one wait", async () => {
    setEdition("cloud");
    members = [OWNER, { ...BO, status: "not-confirmed" }];
    let body: unknown;
    server.use(
      http.post("*/api/user/resend_email", async ({ request }) => {
        body = await request.json();
        return new HttpResponse(null, { status: 200 });
      }),
    );
    const user = renderTeam();

    await user.click(
      await screen.findByRole("button", { name: "Resend email to Bo" }),
    );

    expect(
      await screen.findByRole("button", { name: "Sent to Bo" }),
    ).toBeDisabled();
    expect(body).toEqual({ identifier: "bo@example.com" });
  });

  it("says to wait when the email was sent less than a minute ago", async () => {
    setEdition("cloud");
    members = [OWNER, { ...BO, status: "not-confirmed" }];
    server.use(
      http.post(
        "*/api/user/resend_email",
        () => new HttpResponse(null, { status: 429 }),
      ),
    );
    const user = renderTeam();

    await user.click(
      await screen.findByRole("button", { name: "Resend email to Bo" }),
    );

    expect(await screen.findByRole("alert")).toHaveTextContent("Wait a minute");
    expect(
      screen.getByRole("button", { name: "Resend email to Bo" }),
    ).toBeDisabled();
  });

  it.each(["community", "enterprise"] as const)(
    "offers no email on %s, which sends none",
    async (edition) => {
      setEdition(edition);
      members = [OWNER, { ...BO, status: "not-confirmed" }];
      renderTeam();

      expect(await screen.findByText("Unconfirmed")).toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: /Resend email/ }),
      ).not.toBeInTheDocument();
    },
  );

  async function inviteDi(link?: string) {
    let body: unknown;
    server.use(
      http.post(
        "*/api/namespaces/:tenant/invitations/links",
        async ({ request }) => {
          body = await request.json();
          return HttpResponse.json({ link });
        },
      ),
    );
    const user = renderTeam();
    await user.click(
      await screen.findByRole("button", { name: "Invite people" }),
    );
    const dialog = screen.getByRole("dialog");
    expect(
      within(dialog).getByRole("button", { name: "Invite" }),
    ).toBeDisabled();
    await user.click(
      within(dialog).getByRole("button", { name: "Administrator" }),
    );
    await user.type(
      within(dialog).getByLabelText("Email"),
      "di@example.com{Enter}",
    );
    return { dialog, sent: () => body };
  }

  it("invites with the picked role and hands over the link", async () => {
    const { dialog, sent } = await inviteDi("https://example.com/di");

    expect(
      await within(dialog).findByText("di@example.com is invited"),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByText("https://example.com/di"),
    ).toBeInTheDocument();
    expect(sent()).toEqual({ email: "di@example.com", role: "administrator" });
  });

  it("says when the invited person was added right away", async () => {
    const { dialog } = await inviteDi();

    expect(
      await within(dialog).findByText("di@example.com is in"),
    ).toBeInTheDocument();
  });

  it("says why an invitation was refused, keeping the address", async () => {
    const user = renderTeam();
    server.use(
      http.post("*/api/namespaces/:tenant/invitations/links", () =>
        HttpResponse.json({}, { status: 409 }),
      ),
    );
    await user.click(
      await screen.findByRole("button", { name: "Invite people" }),
    );
    await user.type(screen.getByLabelText("Email"), "bo@example.com{Enter}");

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "already invited",
    );
    expect(screen.getByLabelText("Email")).toHaveValue("bo@example.com");
  });

  it("changes a role once another one is picked", async () => {
    members = [OWNER, BO];
    let body: unknown;
    server.use(
      http.patch(
        "*/api/namespaces/:tenant/members/:uid",
        async ({ request }) => {
          body = await request.json();
          return new HttpResponse(null, { status: 200 });
        },
      ),
    );
    const user = renderTeam();
    await user.click(
      await screen.findByRole("button", { name: "Change the role of Bo" }),
    );
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();

    await user.click(screen.getByRole("button", { name: "Operator" }));
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(body).toEqual({ role: "operator" });
  });

  it("removes a person, keeping the devices marked for the team", async () => {
    members = [OWNER, BO];
    let removed: URL | undefined;
    server.use(
      http.get("*/api/devices", () =>
        jsonWithTotal([mockDevice({ uid: "uid-laptop", name: "laptop" })]),
      ),
      http.delete("*/api/namespaces/:tenant/members/:uid", ({ request }) => {
        removed = new URL(request.url);
        return HttpResponse.json({ tenant_id: "tenant-1" });
      }),
    );
    const user = renderTeam();
    await user.click(await screen.findByRole("button", { name: "Remove Bo" }));
    await user.click(
      await screen.findByRole("checkbox", {
        name: "Keep laptop as a team device",
      }),
    );
    await user.click(screen.getByRole("button", { name: "Remove" }));

    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(removed?.pathname).toMatch(/\/members\/bo$/);
    expect(removed?.searchParams.getAll("keep_devices")).toEqual([
      "uid-laptop",
    ]);
  });

  it("lets a member leave, and says when that failed", async () => {
    members = [{ ...OWNER, role: "operator" }, BO];
    seedAuthStore({ role: "operator", email: "ana@example.com" });
    let left = false;
    server.use(
      http.get("*/api/devices", () => jsonWithTotal([])),
      http.delete("*/api/namespaces/:tenant/members", () => {
        left = true;
        return HttpResponse.json({}, { status: 500 });
      }),
    );
    const user = renderTeam();
    await user.click(await screen.findByRole("button", { name: "Leave" }));
    const dialog = screen.getByRole("dialog");
    await waitFor(() =>
      expect(
        within(dialog).getByRole("button", { name: "Leave" }),
      ).toBeEnabled(),
    );
    await user.click(within(dialog).getByRole("button", { name: "Leave" }));

    expect(await within(dialog).findByRole("alert")).toBeInTheDocument();
    expect(left).toBe(true);
  });

  it("offers the owner no way to leave", async () => {
    members = [OWNER, BO];
    renderTeam();

    expect(
      await screen.findByRole("region", { name: "You" }),
    ).toHaveTextContent("Since");
    expect(
      screen.queryByRole("button", { name: "Leave" }),
    ).not.toBeInTheDocument();
  });
});

import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, onTestFinished, vi } from "vitest";
import type { AccessPolicy, Session } from "@/client";
import { setEdition } from "@/tests/edition";
import {
  mockAccessPolicy,
  mockNamespace,
  mockSession,
  mockSshIdentity,
} from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import RemoteAccess from "../RemoteAccess";

let sessions: Session[] = [];
let policies: AccessPolicy[] = [];
let settings = { session_record: false, connection_announcement: "" };
let edits: unknown[] = [];

function renderPage() {
  render(<RemoteAccess />, {
    wrapper: createTestWrapper({ initialEntries: ["/remote-access"] }),
  });
  return userEvent.setup();
}

beforeEach(() => {
  sessions = [];
  policies = [mockAccessPolicy({ filter: { all: true, tags: [] } })];
  settings = { session_record: false, connection_announcement: "" };
  edits = [];
  setEdition("enterprise");
  seedAuthStore({ role: "owner" });
  server.use(
    http.get("*/api/namespaces/:tenant", () => {
      const namespace = mockNamespace();
      return HttpResponse.json({
        ...namespace,
        settings: { ...namespace.settings, legacy: false, ...settings },
      });
    }),
    http.put("*/api/namespaces/:tenant", async ({ request }) => {
      edits.push(await request.json());
      return HttpResponse.json(mockNamespace());
    }),
    http.get("*/api/ssh-identities", () =>
      HttpResponse.json([
        mockSshIdentity({ id: "a" }),
        mockSshIdentity({ id: "b", expires_at: "2020-01-01T00:00:00Z" }),
      ]),
    ),
    http.get("*/api/access-policies", () => jsonWithTotal(policies)),
    http.get("*/api/sessions", ({ request }) => {
      const filter = new URL(request.url).searchParams.get("filter");
      const open = filter && atob(filter).includes("active");
      return jsonWithTotal(open ? sessions.filter((s) => s.active) : sessions);
    }),
    ...defaultHandlers,
  );
});

describe("friendly Remote Access", () => {
  it("counts what decides who gets in", async () => {
    renderPage();

    expect(
      await screen.findByText("2 keys, 1 no longer works"),
    ).toBeInTheDocument();
    expect(
      await screen.findByText("1 policy, 1 for every device"),
    ).toBeInTheDocument();
    expect(screen.getByText("Nobody is connected.")).toBeInTheDocument();
  });

  it("sets who is connected apart from who was", async () => {
    sessions = [
      mockSession({ uid: "now", active: true, username: "deploy" }),
      mockSession({ uid: "then", username: "backup" }),
    ];
    renderPage();

    expect(
      await screen.findByText("1 session open right now"),
    ).toBeInTheDocument();
    expect(await screen.findByText("Before that")).toBeInTheDocument();
  });

  it("warns when no policy lets anyone in", async () => {
    policies = [];
    renderPage();

    expect(
      await screen.findByText(/Nobody can get in yet/),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Add a policy" })).toHaveAttribute(
      "href",
      "/access-policies/new",
    );
  });

  it("reminds a user without an identity to create one", async () => {
    seedAuthStore({ role: "owner", userId: "someone-new" });
    renderPage();

    expect(
      await screen.findByText("You have no identity here yet"),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Create yours" })).toHaveAttribute(
      "href",
      "/ssh-identities",
    );
  });

  it("says nothing to a user who has an identity", async () => {
    seedAuthStore({
      role: "owner",
      userId: mockSshIdentity().principal_id,
    });
    renderPage();

    expect(await screen.findByText(/2 keys/)).toBeInTheDocument();
    expect(
      screen.queryByText("You have no identity here yet"),
    ).not.toBeInTheDocument();
  });

  it("turns recording on", async () => {
    const user = renderPage();

    await user.click(
      await screen.findByRole("switch", { name: "Record every session" }),
    );

    await waitFor(() =>
      expect(edits).toEqual([{ settings: { session_record: true } }]),
    );
  });

  it("leaves recording out of an edition without it", async () => {
    setEdition("community");
    renderPage();

    expect(await screen.findByText("How someone gets in")).toBeInTheDocument();
    expect(
      screen.queryByRole("switch", { name: "Record every session" }),
    ).not.toBeInTheDocument();
  });

  it("shows the message people get on connecting", async () => {
    settings.connection_announcement = "Authorized use only";
    renderPage();

    expect(await screen.findByText("Authorized use only")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Edit message" }),
    ).toBeInTheDocument();
  });

  it("writes the message everyone sees on connecting", async () => {
    const user = renderPage();
    await user.click(
      await screen.findByRole("button", { name: "Add a message" }),
    );
    const dialog = screen.getByRole("dialog");
    await user.type(
      within(dialog).getByLabelText("Welcome message"),
      "Call Ana first",
    );
    await user.click(within(dialog).getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(edits).toEqual([
      { settings: { connection_announcement: "Call Ana first" } },
    ]);
  });

  it("makes the cloud say what is written to its device", async () => {
    vi.stubGlobal("Uint8Array", new TextEncoder().encode("").constructor);
    onTestFinished(() => {
      vi.unstubAllGlobals();
    });
    const user = renderPage();
    await user.type(
      await screen.findByLabelText(/Try a command/),
      "echo hello there > /dev/cloud{Enter}",
    );

    await waitFor(
      () => expect(screen.getByRole("status")).toHaveTextContent("hello there"),
      { timeout: 4000 },
    );
  });
});

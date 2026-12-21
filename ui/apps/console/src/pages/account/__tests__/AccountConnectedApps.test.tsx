import { defaultScheduler, notifyManager } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, onTestFinished } from "vitest";
import type { McpOAuthGrant } from "@/client";
import { mockNamespace, mockUserSession } from "@/tests/factories";
import { server, jsonWithTotal } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import AccountConnectedApps from "../AccountConnectedApps";

function grant(overrides: Partial<McpOAuthGrant> = {}): McpOAuthGrant {
  return {
    id: "grant-1",
    client_id: "https://claude.ai/oauth/mcp-oauth-client-metadata",
    client_name: "Claude",
    client_uri: "https://claude.ai",
    client_host: "claude.ai",
    client_kind: "ai_client",
    client_built_in: false,
    machine: "",
    machine_name: "",
    namespaces: ["tenant-dev", "tenant-prod"],
    signed_in_at: "2026-12-15T10:00:00Z",
    created_at: "2026-12-15T10:00:00Z",
    last_used_at: "2026-12-15T11:00:00Z",
    expires_at: "2027-01-14T10:00:00Z",
    ...overrides,
  };
}

function thisAndAnotherBrowser() {
  return [
    mockUserSession({ current: true }),
    mockUserSession({ id: "session-2", browser: "Chrome", os: "Windows" }),
  ];
}

async function signOutChrome(user: UserEvent) {
  await user.click(
    await screen.findByRole("button", {
      name: "Sign out \u2068Chrome on Windows\u2069",
    }),
  );
  const dialog = await screen.findByRole("dialog");
  await user.click(within(dialog).getByRole("button", { name: "Sign out" }));
  return dialog;
}

async function signOutOthers(user: UserEvent) {
  await user.click(
    await screen.findByRole("button", {
      name: "Sign out of all other browsers",
    }),
  );
  const dialog = await screen.findByRole("dialog");
  await user.click(
    within(dialog).getByRole("button", { name: "Sign out all" }),
  );
  return dialog;
}

function deliverQueryUpdatesLate() {
  notifyManager.setScheduler((notify) => setTimeout(notify, 20));
  onTestFinished(() => notifyManager.setScheduler(defaultScheduler));
}

function watchForTheGenericFailure() {
  let shown = false;
  const watcher = new MutationObserver(() => {
    shown ||= screen.queryByText(/something went wrong/i) !== null;
  });
  watcher.observe(document.body, {
    subtree: true,
    childList: true,
    characterData: true,
  });
  onTestFinished(() => watcher.disconnect());
  return () => shown;
}

function renderPage() {
  return render(<AccountConnectedApps />, { wrapper: createTestWrapper() });
}

beforeEach(() => {
  seedAuthStore();
  server.use(
    http.get("*/api/namespaces", () =>
      jsonWithTotal([
        mockNamespace({ name: "dev", tenant_id: "tenant-dev" }),
        mockNamespace({ name: "prod", tenant_id: "tenant-prod" }),
      ]),
    ),
    http.get("*/api/users/sessions", () => HttpResponse.json([])),
    http.get("*/api/oauth/grants", () => HttpResponse.json([])),
  );
});

describe("AccountConnectedApps", () => {
  it("lists each connected client with its host and the namespaces it acts in", async () => {
    server.use(
      http.get("*/api/oauth/grants", () => HttpResponse.json([grant()])),
    );
    renderPage();

    const row = await screen.findByRole("listitem");
    expect(within(row).getByText("Claude").tagName).toBe("BDI");
    expect(within(row).getByText("claude.ai")).toBeInTheDocument();
    expect(within(row).getByText("dev, prod")).toBeInTheDocument();
  });

  it("lists the command line by the machine it signed in on", async () => {
    server.use(
      http.get("*/api/oauth/grants", () =>
        HttpResponse.json([
          grant({
            client_id: "shellhub-cli",
            client_name: "ShellHub command line",
            client_uri: "",
            client_host: "127.0.0.1",
            client_kind: "command_line",
            client_built_in: true,
            machine: "SHA256:Y0f3n8Ne6sCqH1k4W2p9a7XvJ5r0LmTzQbUdEoGiKsA",
            machine_name: "laptop",
          }),
        ]),
      ),
    );
    renderPage();

    const row = await screen.findByRole("listitem");
    expect(within(row).getByText("laptop")).toBeInTheDocument();
    expect(within(row).getByText("SHA256:Y0f3n8Ne")).toBeInTheDocument();
    expect(within(row).queryByText("127.0.0.1")).not.toBeInTheDocument();
    expect(within(row).getByText("Made by ShellHub")).toBeInTheDocument();
    expect(
      within(row).getByRole("button", { name: /Disconnect .*laptop/ }),
    ).toBeInTheDocument();
  });

  it("tells apart two machines that share a name by their keys", async () => {
    const machine = (id: string, key: string) =>
      grant({
        id,
        client_id: "shellhub-cli",
        client_name: "ShellHub command line",
        client_kind: "command_line",
        client_built_in: true,
        machine: key,
        machine_name: "ubuntu",
      });
    server.use(
      http.get("*/api/oauth/grants", () =>
        HttpResponse.json([
          machine(
            "grant-1",
            "SHA256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
          ),
          machine(
            "grant-2",
            "SHA256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
          ),
        ]),
      ),
    );
    renderPage();

    const rows = await screen.findAllByRole("listitem");
    expect(rows).toHaveLength(2);
    expect(within(rows[0]).getByText("SHA256:aaaaaaaa")).toBeInTheDocument();
    expect(within(rows[1]).getByText("SHA256:bbbbbbbb")).toBeInTheDocument();
  });

  it("says how each empty section fills", async () => {
    renderPage();

    expect(await screen.findByText(/no browser to show/i)).toBeInTheDocument();
    expect(
      await screen.findByText(/no machine is signed in/i),
    ).toBeInTheDocument();
    expect(
      await screen.findByText(/no ai client is connected/i),
    ).toBeInTheDocument();
  });

  it("says only why a client could not be disconnected", async () => {
    const user = userEvent.setup();
    deliverQueryUpdatesLate();
    const genericFailureShown = watchForTheGenericFailure();
    server.use(
      http.get("*/api/oauth/grants", () => HttpResponse.json([grant()])),
      http.delete("*/api/oauth/grants/:id", () =>
        HttpResponse.json(
          { message: "internal server error" },
          { status: 500 },
        ),
      ),
    );
    renderPage();

    await user.click(
      await screen.findByRole("button", {
        name: "Disconnect \u2068Claude\u2069",
      }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("button", { name: "Disconnect" }),
    );

    expect(
      await within(dialog).findByText(/failed to disconnect/i),
    ).toBeInTheDocument();
    expect(genericFailureShown()).toBe(false);
  });

  it("disconnects a client after confirming", async () => {
    const user = userEvent.setup();
    let grants = [grant()];
    let revoked = "";
    server.use(
      http.get("*/api/oauth/grants", () => HttpResponse.json(grants)),
      http.delete("*/api/oauth/grants/:id", ({ params }) => {
        revoked = String(params.id);
        grants = [];
        return new HttpResponse(null, { status: 204 });
      }),
    );
    renderPage();

    await user.click(
      await screen.findByRole("button", {
        name: "Disconnect \u2068Claude\u2069",
      }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("button", { name: "Disconnect" }),
    );

    await waitFor(() => expect(revoked).toBe("grant-1"));
    expect(
      await screen.findByText(/no ai client is connected/i),
    ).toBeInTheDocument();
  });

  it("puts the command line and the AI clients in their own sections", async () => {
    server.use(
      http.get("*/api/oauth/grants", () =>
        HttpResponse.json([
          grant(),
          grant({
            id: "grant-2",
            client_id: "shellhub-cli",
            client_name: "ShellHub command line",
            client_kind: "command_line",
            client_built_in: true,
            machine: "SHA256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
            machine_name: "laptop",
          }),
        ]),
      ),
    );
    renderPage();

    const cli = await screen.findByRole("list", { name: "Command line" });
    expect(await within(cli).findByText("laptop")).toBeInTheDocument();
    expect(within(cli).queryByText("Claude")).not.toBeInTheDocument();

    const ai = screen.getByRole("list", { name: "AI clients" });
    expect(within(ai).getByText("Claude")).toBeInTheDocument();
    expect(within(ai).queryByText("laptop")).not.toBeInTheDocument();
  });

  it("lists each browser, marking this one and a support session", async () => {
    server.use(
      http.get("*/api/users/sessions", () =>
        HttpResponse.json([
          mockUserSession({ current: true }),
          mockUserSession({
            id: "session-2",
            browser: "Chrome",
            os: "Windows",
            remote_ip: "198.51.100.4",
            impersonated: true,
          }),
        ]),
      ),
    );
    renderPage();

    const browsers = await screen.findByRole("list", { name: "Browsers" });
    const rows = await within(browsers).findAllByRole("listitem");
    expect(rows).toHaveLength(2);

    expect(within(rows[0]).getByText("Firefox on Linux")).toBeInTheDocument();
    expect(within(rows[0]).getByText("This browser")).toBeInTheDocument();
    expect(within(rows[0]).getByText(/203\.0\.113\.7/)).toBeInTheDocument();
    expect(within(rows[0]).queryByRole("button")).not.toBeInTheDocument();

    expect(within(rows[1]).getByText("Chrome on Windows")).toBeInTheDocument();
    expect(within(rows[1]).getByText("Support session")).toBeInTheDocument();
    expect(
      within(rows[1]).getByRole("button", {
        name: "Sign out \u2068Chrome on Windows\u2069",
      }),
    ).toBeInTheDocument();
  });

  it("signs out another browser after confirming", async () => {
    const user = userEvent.setup();
    let sessions = thisAndAnotherBrowser();
    let ended = "";
    server.use(
      http.get("*/api/users/sessions", () => HttpResponse.json(sessions)),
      http.delete("*/api/users/sessions/:id", ({ params }) => {
        ended = String(params.id);
        sessions = sessions.filter((s) => s.id !== ended);
        return new HttpResponse(null, { status: 200 });
      }),
    );
    renderPage();

    await signOutChrome(user);

    await waitFor(() => expect(ended).toBe("session-2"));
    await waitFor(() =>
      expect(screen.queryByText("Chrome on Windows")).not.toBeInTheDocument(),
    );
  });

  it("signs out every other browser at once", async () => {
    const user = userEvent.setup();
    let sessions = thisAndAnotherBrowser();
    let endedOthers = false;
    server.use(
      http.get("*/api/users/sessions", () => HttpResponse.json(sessions)),
      http.delete("*/api/users/sessions", () => {
        endedOthers = true;
        sessions = sessions.filter((s) => s.current);
        return new HttpResponse(null, { status: 200 });
      }),
    );
    renderPage();

    await signOutOthers(user);

    await waitFor(() => expect(endedOthers).toBe(true));
    await waitFor(() =>
      expect(screen.queryByText("Chrome on Windows")).not.toBeInTheDocument(),
    );
    expect(
      screen.queryByRole("button", { name: "Sign out of all other browsers" }),
    ).not.toBeInTheDocument();
  });

  it("offers to sign out other browsers only when there are any", async () => {
    server.use(
      http.get("*/api/users/sessions", () =>
        HttpResponse.json([mockUserSession({ current: true })]),
      ),
    );
    renderPage();

    expect(await screen.findByText("This browser")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Sign out of all other browsers" }),
    ).not.toBeInTheDocument();
  });

  it("does not offer to sign out other browsers when this one is not listed", async () => {
    server.use(
      http.get("*/api/users/sessions", () =>
        HttpResponse.json([
          mockUserSession(),
          mockUserSession({
            id: "session-2",
            browser: "Chrome",
            os: "Windows",
          }),
        ]),
      ),
    );
    renderPage();

    expect(await screen.findByText("Chrome on Windows")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Sign out of all other browsers" }),
    ).not.toBeInTheDocument();
  });

  it("says when the browsers could not be loaded", async () => {
    server.use(
      http.get("*/api/users/sessions", () =>
        HttpResponse.json({ message: "internal" }, { status: 500 }),
      ),
    );
    renderPage();

    expect(
      await screen.findByText(/failed to load your browsers/i),
    ).toBeInTheDocument();
  });

  it("says only why a browser could not be signed out", async () => {
    const user = userEvent.setup();
    deliverQueryUpdatesLate();
    const genericFailureShown = watchForTheGenericFailure();
    server.use(
      http.get("*/api/users/sessions", () =>
        HttpResponse.json(thisAndAnotherBrowser()),
      ),
      http.delete("*/api/users/sessions/:id", () =>
        HttpResponse.json({ message: "internal" }, { status: 500 }),
      ),
    );
    renderPage();

    const dialog = await signOutChrome(user);

    expect(
      await within(dialog).findByText(/failed to sign out/i),
    ).toBeInTheDocument();
    expect(genericFailureShown()).toBe(false);
  });

  it("says only why the other browsers could not be signed out", async () => {
    const user = userEvent.setup();
    deliverQueryUpdatesLate();
    const genericFailureShown = watchForTheGenericFailure();
    server.use(
      http.get("*/api/users/sessions", () =>
        HttpResponse.json(thisAndAnotherBrowser()),
      ),
      http.delete("*/api/users/sessions", () =>
        HttpResponse.json({ message: "internal" }, { status: 500 }),
      ),
    );
    renderPage();

    const dialog = await signOutOthers(user);

    expect(
      await within(dialog).findByText(/failed to sign out the other browsers/i),
    ).toBeInTheDocument();
    expect(genericFailureShown()).toBe(false);
  });
});

import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, it, expect, beforeEach, vi } from "vitest";
import { http, HttpResponse } from "msw";
import type { ListWebSshSessionsResponse } from "@/client";
import { server, jsonWithTotal } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import { mockKeptTerminal, mockNamespace } from "@/tests/factories";
import { setEdition } from "@/tests/edition";
import { seedAuthStore, VALID_JWT } from "@/tests/seedAuthStore";
import { useAuthStore } from "@/stores/authStore";
import { useCommandPaletteStore } from "@/stores/commandPaletteStore";
import { useTerminalStore } from "@/stores/terminalStore";
import { useWorkspaceTabsStore } from "@/stores/workspaceTabsStore";
import ResumeTerminalsDialog from "@/components/commandPalette/ResumeTerminalsDialog";

const HERE = "tenant-456";
const ELSEWHERE = "t-beta";

function serve(terminals: ListWebSshSessionsResponse) {
  let listed = terminals;
  const ended: unknown[] = [];
  server.use(
    http.get("*/ws/ssh/sessions", () => HttpResponse.json(listed)),
    http.post("*/ws/ssh/session/end", async ({ request }) => {
      const body = (await request.json()) as { session: string };
      ended.push(body);
      listed = listed.filter((t) => t.session !== body.session);
      return new HttpResponse(null, { status: 204 });
    }),
  );
  return ended;
}

async function openDialog() {
  render(<ResumeTerminalsDialog />, {
    wrapper: createTestWrapper({ initialEntries: ["/dashboard"] }),
  });
  useCommandPaletteStore.getState().show("resume");
  return {
    user: userEvent.setup(),
    dialog: await screen.findByRole("dialog", { name: "Resume a terminal" }),
  };
}

async function clickRow(
  user: ReturnType<typeof userEvent.setup>,
  dialog: HTMLElement,
  device: string,
  button: string,
) {
  const row = await within(dialog).findByRole("listitem", {
    name: new RegExp(`^${device} as`),
  });
  await user.click(within(row).getByRole("button", { name: button }));
}

describe("ResumeTerminalsDialog", () => {
  beforeEach(() => {
    setEdition("community");
    seedAuthStore();
    useCommandPaletteStore.setState({ view: null });
    useTerminalStore.setState({ sessions: [], windowOrder: [] });
    useWorkspaceTabsStore.setState({ tabs: [], failures: {} });
    server.use(
      http.get("*/api/namespaces", () =>
        jsonWithTotal([
          mockNamespace({ tenant_id: HERE, name: "dev" }),
          mockNamespace({ tenant_id: ELSEWHERE, name: "beta" }),
        ]),
      ),
    );
  });

  it("lists the kept terminals by namespace", async () => {
    serve([
      mockKeptTerminal(),
      mockKeptTerminal({
        session: "uid-2",
        tenant_id: ELSEWHERE,
        device_name: "db-01",
        username: "admin",
        detached_at: null,
        attached: true,
      }),
    ]);

    const { dialog } = await openDialog();

    const here = await within(dialog).findByRole("group", { name: "dev" });
    expect(within(here).getByText("web-01")).toBeInTheDocument();
    expect(within(here).getByText(/root/)).toBeInTheDocument();
    const elsewhere = within(dialog).getByRole("group", { name: "beta" });
    expect(within(elsewhere).getByText("db-01")).toBeInTheDocument();
    expect(
      within(elsewhere).getByText(/attached elsewhere/i),
    ).toBeInTheDocument();
  });

  it("says when the server keeps no terminal", async () => {
    serve([]);

    const { dialog } = await openDialog();

    expect(
      await within(dialog).findByText("No terminal to resume"),
    ).toBeInTheDocument();
  });

  it("opens the terminal on the kept session", async () => {
    serve([mockKeptTerminal()]);
    const { dialog, user } = await openDialog();
    await clickRow(user, dialog, "web-01", "Resume");

    expect(useTerminalStore.getState().sessions).toEqual([
      expect.objectContaining({
        deviceUid: "device-1",
        deviceName: "web-01",
        username: "root",
        sessionUid: "uid-1",
        tenant: HERE,
        state: "shown",
      }),
    ]);
    expect(useCommandPaletteStore.getState().view).toBeNull();
  });

  it("switches to the terminal's namespace before resuming it", async () => {
    server.use(
      http.get("*/api/auth/token/:tenant", () =>
        HttpResponse.json({ token: VALID_JWT, role: "owner" }),
      ),
    );
    serve([mockKeptTerminal({ tenant_id: ELSEWHERE })]);
    const { dialog, user } = await openDialog();
    await clickRow(user, dialog, "web-01", "Resume");

    await vi.waitFor(() =>
      expect(useTerminalStore.getState().sessions).toEqual([
        expect.objectContaining({ sessionUid: "uid-1", tenant: ELSEWHERE }),
      ]),
    );
    expect(useAuthStore.getState().tenant).toBe(ELSEWHERE);
  });

  it("opens one window when Resume is clicked again while entering the namespace", async () => {
    let enter = () => {};
    const entered = new Promise<void>((resolve) => {
      enter = resolve;
    });
    server.use(
      http.get("*/api/auth/token/:tenant", async () => {
        await entered;
        return HttpResponse.json({ token: VALID_JWT, role: "owner" });
      }),
    );
    serve([mockKeptTerminal({ tenant_id: ELSEWHERE })]);
    const { dialog, user } = await openDialog();
    await clickRow(user, dialog, "web-01", "Resume");
    await clickRow(user, dialog, "web-01", "Resume");
    enter();

    await vi.waitFor(() =>
      expect(useCommandPaletteStore.getState().view).toBeNull(),
    );
    expect(useTerminalStore.getState().sessions).toEqual([
      expect.objectContaining({ sessionUid: "uid-1" }),
    ]);
  });

  it("says when it cannot enter the terminal's namespace, and opens nothing", async () => {
    server.use(
      http.get("*/api/auth/token/:tenant", () =>
        HttpResponse.json({ message: "forbidden" }, { status: 403 }),
      ),
    );
    serve([mockKeptTerminal({ tenant_id: ELSEWHERE })]);
    const { dialog, user } = await openDialog();
    await clickRow(user, dialog, "web-01", "Resume");

    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "Could not enter beta to resume the terminal.",
    );
    expect(useTerminalStore.getState().sessions).toEqual([]);
  });

  it("asks before taking a terminal another browser is attached to", async () => {
    serve([mockKeptTerminal({ detached_at: null, attached: true })]);
    const { dialog, user } = await openDialog();
    await clickRow(user, dialog, "web-01", "Resume");

    expect(useTerminalStore.getState().sessions).toEqual([]);
    const confirm = await screen.findByRole("dialog", {
      name: "Take over this terminal?",
    });
    await user.click(
      within(confirm).getByRole("button", { name: "Take over" }),
    );

    await vi.waitFor(() =>
      expect(useTerminalStore.getState().sessions).toEqual([
        expect.objectContaining({ sessionUid: "uid-1" }),
      ]),
    );
  });

  it("brings forward a terminal already open in this tab instead of resuming it again", async () => {
    serve([mockKeptTerminal({ detached_at: null, attached: true })]);
    useTerminalStore.getState().open({
      deviceUid: "device-1",
      deviceName: "web-01",
      username: "root",
      password: "",
      tenant: HERE,
      sessionUid: "uid-1",
    });
    useTerminalStore.getState().minimizeAll();
    const { dialog, user } = await openDialog();
    await clickRow(user, dialog, "web-01", "Show");

    expect(useTerminalStore.getState().sessions).toEqual([
      expect.objectContaining({ sessionUid: "uid-1", state: "shown" }),
    ]);
  });

  it("resumes a terminal whose window in this tab ended, in place of that window", async () => {
    serve([mockKeptTerminal({ detached_at: null, attached: true })]);
    useTerminalStore.getState().open({
      deviceUid: "device-1",
      deviceName: "web-01",
      username: "root",
      password: "",
      tenant: HERE,
      sessionUid: "uid-1",
    });
    const [ended] = useTerminalStore.getState().sessions;
    useTerminalStore.getState().setConnectionStatus(ended.id, "disconnected");
    const { dialog, user } = await openDialog();
    await clickRow(user, dialog, "web-01", "Resume");

    const confirm = await screen.findByRole("dialog", {
      name: "Take over this terminal?",
    });
    await user.click(
      within(confirm).getByRole("button", { name: "Take over" }),
    );

    await vi.waitFor(() =>
      expect(useTerminalStore.getState().sessions).toEqual([
        expect.objectContaining({
          sessionUid: "uid-1",
          connectionStatus: "connecting",
        }),
      ]),
    );
  });

  it("says when a terminal could not be ended, and keeps its row", async () => {
    serve([mockKeptTerminal()]);
    server.use(
      http.post("*/ws/ssh/session/end", () =>
        HttpResponse.json(null, { status: 500 }),
      ),
    );
    const { dialog, user } = await openDialog();
    await clickRow(user, dialog, "web-01", "End");

    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "Could not end the terminal.",
    );
    expect(within(dialog).getByText("web-01")).toBeInTheDocument();
  });

  it("keeps a terminal's End disabled while it ends, when another one is ended meanwhile", async () => {
    serve([
      mockKeptTerminal(),
      mockKeptTerminal({ session: "uid-2", device_name: "db-01" }),
    ]);
    server.use(
      http.post("*/ws/ssh/session/end", async ({ request }) => {
        const { session } = (await request.json()) as { session: string };
        if (session === "uid-1") await new Promise(() => {});
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const { dialog, user } = await openDialog();
    await clickRow(user, dialog, "web-01", "End");
    await clickRow(user, dialog, "db-01", "End");

    const row = within(dialog).getByRole("listitem", { name: /^web-01 as/ });
    expect(within(row).getByRole("button", { name: "End" })).toBeDisabled();
  });

  it("ends a terminal and removes its row", async () => {
    const ended = serve([
      mockKeptTerminal(),
      mockKeptTerminal({ session: "uid-2", device_name: "db-01" }),
    ]);
    const { dialog, user } = await openDialog();
    await clickRow(user, dialog, "web-01", "End");

    await vi.waitFor(() =>
      expect(within(dialog).queryByText("web-01")).not.toBeInTheDocument(),
    );
    expect(ended).toEqual([{ session: "uid-1" }]);
    expect(within(dialog).getByText("db-01")).toBeInTheDocument();
  });
});

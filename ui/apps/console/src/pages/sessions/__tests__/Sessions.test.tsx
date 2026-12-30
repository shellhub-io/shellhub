import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router-dom";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { useInterfaceStore } from "@/stores/interfaceStore";
import { useRecordingsStore } from "@/stores/recordingsStore";
import { useTerminalStore } from "@/stores/terminalStore";
import {
  mockNamespace,
  mockRecordingMeta,
  mockSession,
} from "@/tests/factories";
import { server, jsonWithTotal } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import Sessions from "../index";

const mockNavigate = vi.hoisted(() => vi.fn());

vi.mock("react-router-dom", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-router-dom")>();
  return { ...actual, useNavigate: () => mockNavigate };
});

function setSessions(
  sessions: ReturnType<typeof mockSession>[],
  total?: number,
) {
  server.use(
    http.get("*/api/sessions", () =>
      jsonWithTotal(sessions, total ?? sessions.length),
    ),
  );
}

function renderSessions(initialEntries: string[] = ["/"]) {
  return render(
    <MemoryRouter initialEntries={initialEntries}>
      <Sessions />
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  useTerminalStore.setState({ sessions: [], recordings: [] });
  useRecordingsStore.setState({ recordings: [] });
  setSessions([]);
  server.use(
    http.post(
      "*/api/sessions/:uid/close",
      () => new HttpResponse(null, { status: 204 }),
    ),
    http.get("*/api/sessions/:uid/records/:seat", () =>
      HttpResponse.json({}, { status: 404 }),
    ),
    http.get("*/api/namespaces/api-key", () => HttpResponse.json([])),
  );
});

describe("Sessions", () => {
  describe("initial load", () => {
    it("shows empty state when there are no sessions", async () => {
      renderSessions();
      expect(await screen.findByText("No sessions found")).toBeInTheDocument();
    });
  });

  describe("session row", () => {
    it("navigates to session detail when a row is clicked", async () => {
      const user = userEvent.setup();
      setSessions([mockSession({ uid: "session-abc" })]);
      renderSessions();

      await user.click(await screen.findByText("root"));

      expect(mockNavigate).toHaveBeenCalledWith("/sessions/session-abc");
    });
  });

  describe("logsError banner", () => {
    it("shows an error banner when fetching recording fails", async () => {
      const user = userEvent.setup();
      setSessions([mockSession({ uid: "s-1", recorded: true })]);
      renderSessions();

      await user.click(await screen.findByTitle("Play recording"));

      expect(
        await screen.findByText("Failed to load recording"),
      ).toBeInTheDocument();
    });
  });

  describe("play recording", () => {
    it("disables the play button while the recording is loading", async () => {
      const user = userEvent.setup();
      server.use(
        http.get(
          "*/api/sessions/:uid/records/:seat",
          () => new Promise(() => {}),
        ),
      );
      setSessions([mockSession({ uid: "session-1", recorded: true })]);
      renderSessions();

      const btn = await screen.findByTitle("Play recording");
      expect(btn).not.toBeDisabled();

      await user.click(btn);

      await waitFor(() => expect(btn).toBeDisabled());
    });

    it("opens the recording in its own tab once it loads", async () => {
      const user = userEvent.setup();
      server.use(
        http.get("*/api/sessions/:uid/records/:seat", () =>
          HttpResponse.text("asciicast-data"),
        ),
      );
      setSessions([mockSession({ uid: "session-1", recorded: true })]);
      renderSessions();

      await user.click(await screen.findByTitle("Play recording"));

      await waitFor(() =>
        expect(useTerminalStore.getState().recordings).toEqual([
          expect.objectContaining({
            id: "session-1",
            logs: "asciicast-data",
            shown: true,
          }),
        ]),
      );
    });

    it("opens no tab when the recording fails to load", async () => {
      const user = userEvent.setup();
      setSessions([mockSession({ uid: "session-1", recorded: true })]);
      renderSessions();

      await user.click(await screen.findByTitle("Play recording"));

      expect(
        await screen.findByText("Failed to load recording"),
      ).toBeInTheDocument();
      expect(useTerminalStore.getState().recordings).toEqual([]);
    });
  });

  describe("recording actions", () => {
    it("offers them for a session the server recorded", async () => {
      setSessions([mockSession({ uid: "session-1", recorded: true })]);
      renderSessions();

      expect(
        await screen.findByRole("button", { name: "Recording actions" }),
      ).toBeInTheDocument();
    });

    it("offers them for a session the browser holds a copy of", async () => {
      useRecordingsStore.setState({
        recordings: [mockRecordingMeta({ sessionUid: "session-1" })],
      });
      setSessions([mockSession({ uid: "session-1", recorded: false })]);
      renderSessions();

      expect(
        await screen.findByRole("button", { name: "Recording actions" }),
      ).toBeInTheDocument();
    });

    it("offers none for a session with no recording", async () => {
      setSessions([mockSession({ uid: "session-1", recorded: false })]);
      renderSessions();

      await screen.findByTitle("This session was not recorded");
      expect(
        screen.queryByRole("button", { name: "Recording actions" }),
      ).not.toBeInTheDocument();
    });

    it("holds back playing and downloading while the session is active", async () => {
      const user = userEvent.setup();
      setSessions([
        mockSession({ uid: "session-1", recorded: true, active: true }),
      ]);
      renderSessions();

      const play = await screen.findByRole("button", {
        name: "Play recording",
      });
      expect(play).toBeDisabled();
      expect(play).toHaveAccessibleDescription(
        "Available when the session ends",
      );

      await user.click(
        screen.getByRole("button", { name: "Recording actions" }),
      );

      const download = screen.getByRole("menuitem", {
        name: "Download recording",
      });
      expect(download).toHaveAttribute("aria-disabled", "true");
      expect(download).toHaveAccessibleDescription(
        "Available when the session ends",
      );
    });

    it("still says an active session was not recorded", async () => {
      setSessions([mockSession({ uid: "session-1", active: true })]);
      renderSessions();

      expect(
        await screen.findByRole("button", { name: "Play recording" }),
      ).toHaveAccessibleDescription("This session was not recorded");
    });

    it("deletes the recording of every seat of the session", async () => {
      const user = userEvent.setup();
      const deleted: string[] = [];
      server.use(
        http.delete("*/api/sessions/:uid/records/:seat", ({ params }) => {
          deleted.push(String(params.seat));
          return new HttpResponse(null, { status: 200 });
        }),
        http.get("*/api/sessions/:uid", () =>
          HttpResponse.json(mockSession({ uid: "session-1", recorded: true })),
        ),
      );
      setSessions([
        mockSession({
          uid: "session-1",
          recorded: true,
          events: {
            types: ["pty-req", "shell"],
            seats: [0, 1],
            first: "pty-req",
          },
        }),
      ]);
      renderSessions();

      await user.click(
        await screen.findByRole("button", { name: "Recording actions" }),
      );
      await user.click(
        screen.getByRole("menuitem", { name: "Delete recording" }),
      );
      await user.click(
        within(screen.getByRole("dialog")).getByRole("button", {
          name: "Delete recording",
        }),
      );

      await waitFor(() => expect(deleted).toEqual(["0", "1"]));
    });

    it("opens the menu without opening the session", async () => {
      const user = userEvent.setup();
      setSessions([mockSession({ uid: "session-1", recorded: true })]);
      renderSessions();

      await user.click(
        await screen.findByRole("button", { name: "Recording actions" }),
      );

      expect(
        screen.getByRole("menuitem", { name: "Download recording" }),
      ).toBeInTheDocument();
      expect(mockNavigate).not.toHaveBeenCalled();
    });
  });

  describe("in the friendly interface", () => {
    beforeEach(() => useInterfaceStore.getState().setInterface("friendly"));
    afterEach(() => useInterfaceStore.getState().setInterface("classic"));

    it("offers only playing on a session that ended", async () => {
      setSessions([mockSession({ recorded: true })]);
      renderSessions();

      expect(
        await screen.findByRole("button", { name: /^Watch the / }),
      ).toBeEnabled();
      expect(screen.getAllByRole("button")).toHaveLength(1);
    });

    it("offers only closing on a session still open", async () => {
      setSessions([mockSession({ recorded: true, active: true })]);
      renderSessions();

      expect(
        await screen.findByRole("button", { name: "Close session" }),
      ).toBeInTheDocument();
      expect(screen.getAllByRole("button")).toHaveLength(1);
    });
  });

  describe("principal", () => {
    beforeEach(() => {
      seedAuthStore({ tenant: "tenant-456" });
      server.use(
        http.get("*/api/namespaces/tenant-456", () =>
          HttpResponse.json(mockNamespace()),
        ),
      );
    });

    it("names who opened each session", async () => {
      setSessions([
        mockSession({ principal: { kind: "user", id: "user-123" } }),
      ]);

      renderSessions();

      expect(await screen.findByText("admin@test.com")).toBeInTheDocument();
    });

    it("keeps an AI client's name and intent from reordering the row", async () => {
      setSessions([
        mockSession({
          principal: { kind: "user", id: "user-123" },
          client_name: "\u202eevil",
          intent: "\u202echeck the disk",
        }),
      ]);

      renderSessions();

      expect((await screen.findByText("\u202eevil")).tagName).toBe("BDI");
      expect(screen.getByText("\u202echeck the disk").tagName).toBe("BDI");
    });

    it("names nobody for a session in a legacy namespace", async () => {
      setSessions([mockSession({ principal: undefined })]);

      renderSessions();

      await screen.findByText(mockSession().username);
      expect(screen.queryByText("admin@test.com")).not.toBeInTheDocument();
    });
  });
});

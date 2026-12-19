import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { server, jsonWithTotal } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import {
  mockNamespace,
  mockRecordingMeta,
  mockSession,
} from "@/tests/factories";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { decodeB64url } from "@/tests/decodeB64url";
import { setEdition } from "@/tests/edition";
import { LocationProbe } from "@/tests/LocationProbe";
import { useAuthStore } from "@/stores/authStore";
import { useTerminalStore } from "@/stores/terminalStore";
import { useRecordingsStore } from "@/stores/recordingsStore";
import Sessions from "../index";
import { SESSION_LOGIN_MAX_LENGTH } from "../sessionFilter";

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

function recordSessionRequests(sessions = [mockSession()]) {
  const requests: URLSearchParams[] = [];
  server.use(
    http.get("*/api/sessions", ({ request }) => {
      requests.push(new URL(request.url).searchParams);
      return jsonWithTotal(sessions, sessions.length);
    }),
  );

  const decodeFilter = (params: URLSearchParams | undefined) => {
    const filter = params?.get("filter");
    return filter ? decodeB64url(filter) : undefined;
  };

  return {
    count: () => requests.length,
    filtersSince: (index: number) => requests.slice(index).map(decodeFilter),
    lastFilter: () => decodeFilter(requests.at(-1)),
    lastPage: () => requests.at(-1)?.get("page"),
  };
}

function buildCondition(name: string, operator: string, value: unknown) {
  return { type: "property", params: { name, operator, value } };
}

const AND = { type: "operator", params: { name: "and" } };

let locationSearch = "";

function renderSessions(initialEntries: string[] = ["/"]) {
  return render(
    <MemoryRouter initialEntries={initialEntries}>
      <Sessions />
      <LocationProbe onLocation={(search) => (locationSearch = search)} />
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
}

async function pick(menu: RegExp, option: string, user = userEvent.setup()) {
  await user.click(await screen.findByRole("button", { name: menu }));
  await user.click(screen.getByRole("menuitem", { name: option }));
}

beforeEach(() => {
  vi.clearAllMocks();
  setEdition("community");
  useAuthStore.setState(useAuthStore.getInitialState(), true);
  locationSearch = "";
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
          events: { types: ["pty-req", "shell"], seats: [0, 1], first: "pty-req" },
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

  describe("filters", () => {
    it("filters by the exact login typed", async () => {
      const user = userEvent.setup();
      const requests = recordSessionRequests();
      renderSessions();

      await user.type(
        await screen.findByRole("searchbox", { name: "Filter sessions by login" }),
        "root",
      );

      await waitFor(() =>
        expect(requests.lastFilter()).toEqual([buildCondition("username", "eq", "root")]),
      );
      expect(new URLSearchParams(locationSearch).get("search")).toBe("root");
    });

    it("keeps a pasted login to the length a session can hold", async () => {
      const user = userEvent.setup();
      const requests = recordSessionRequests();
      renderSessions();

      await user.click(
        await screen.findByRole("searchbox", { name: "Filter sessions by login" }),
      );
      await user.paste("a".repeat(SESSION_LOGIN_MAX_LENGTH + 1));

      await waitFor(() =>
        expect(requests.lastFilter()).toEqual([
          buildCondition("username", "eq", "a".repeat(SESSION_LOGIN_MAX_LENGTH)),
        ]),
      );
    });

    it.each([
      { menu: /^Status:/, option: "Active", sent: buildCondition("active", "bool", true) },
      { menu: /^Status:/, option: "Closed", sent: buildCondition("active", "bool", false) },
      { menu: /^Auth:/, option: "Accepted", sent: buildCondition("authenticated", "bool", true) },
      { menu: /^Auth:/, option: "Failed", sent: buildCondition("authenticated", "bool", false) },
    ])("sends $option from the $menu menu", async ({ menu, option, sent }) => {
      const requests = recordSessionRequests();
      renderSessions();

      await pick(menu, option);

      await waitFor(() => expect(requests.lastFilter()).toEqual([sent]));
    });

    it("limits the list to sessions started after a preset cutoff", async () => {
      const requests = recordSessionRequests();
      renderSessions();

      await pick(/^Started:/, "Last 24 hours");

      await waitFor(() =>
        expect(requests.lastFilter()).toEqual([
          buildCondition("started_at", "gt", expect.any(String)),
        ]),
      );
      expect(new URLSearchParams(locationSearch).get("started")).toBe("24h");
    });

    describe("custom range", () => {
      beforeEach(() => {
        vi.useFakeTimers({ toFake: ["Date"], now: new Date(2026, 11, 15, 12) });
      });

      afterEach(() => {
        vi.useRealTimers();
      });

      it("limits the list to the days picked in the calendar", async () => {
        const user = userEvent.setup();
        const requests = recordSessionRequests();
        renderSessions();

        await pick(/^Started:/, "Custom range", user);
        await user.click(screen.getByRole("button", { name: "Days: Any" }));
        await user.click(screen.getByRole("button", { name: /December 7th, 2026/ }));
        await user.click(screen.getByRole("button", { name: /December 8th, 2026/ }));

        await waitFor(() =>
          expect(requests.lastFilter()).toEqual([
            buildCondition("started_at", "gt", "2026-12-06T23:59:59.999999Z"),
            AND,
            buildCondition("started_at", "lt", "2026-12-09T00:00:00.000Z"),
          ]),
        );
      });

      it("starts a range from a lone last day in the URL", async () => {
        const user = userEvent.setup();
        const requests = recordSessionRequests();
        renderSessions(["/?started=custom&to=2026-12-08"]);

        await user.click(await screen.findByRole("button", { name: "Days: Until Dec 8" }));
        await user.click(screen.getByRole("button", { name: /December 10th, 2026/ }));

        await waitFor(() =>
          expect(requests.lastFilter()).toEqual([
            buildCondition("started_at", "gt", "2026-12-07T23:59:59.999999Z"),
            AND,
            buildCondition("started_at", "lt", "2026-12-11T00:00:00.000Z"),
          ]),
        );
      });

      it.each([
        { days: "from=2026-12-07&to=2026-12-08", label: "Dec 7 – Dec 8" },
        { days: "from=2026-12-07&to=2026-12-07", label: "Dec 7" },
        { days: "from=2026-12-08&to=2026-12-07", label: "Dec 7 – Dec 8" },
        { days: "from=2025-12-07&to=2026-12-08", label: "Dec 7, 2025 – Dec 8" },
        { days: "from=2026-12-07", label: "From Dec 7" },
        { days: "to=2026-12-08", label: "Until Dec 8" },
        { days: "from=2026-13-01&to=2026-12-01", label: "Until Dec 1" },
      ])("names $days as $label", async ({ days, label }) => {
        recordSessionRequests();
        renderSessions([`/?started=custom&${days}`]);

        expect(await screen.findByRole("button", { name: `Days: ${label}` })).toBeInTheDocument();
      });

      it("offers no day after today", async () => {
        const user = userEvent.setup();
        recordSessionRequests();
        renderSessions(["/?started=custom"]);

        await user.click(await screen.findByRole("button", { name: "Days: Any" }));

        expect(screen.getByRole("button", { name: /December 16th, 2026/ })).toBeDisabled();
        expect(screen.getByRole("button", { name: /December 15th, 2026/ })).toBeEnabled();
      });
    });

    it("joins every filter with one and", async () => {
      const requests = recordSessionRequests();

      renderSessions(["/?search=root&status=active&auth=failed"]);

      await waitFor(() =>
        expect(requests.lastFilter()).toEqual([
          buildCondition("username", "eq", "root"),
          AND,
          buildCondition("active", "bool", true),
          buildCondition("authenticated", "bool", false),
        ]),
      );
    });

    it("returns to the first page when a filter changes", async () => {
      const requests = recordSessionRequests();
      renderSessions(["/?page=2"]);

      await pick(/^Auth:/, "Failed");

      await waitFor(() => expect(requests.lastPage()).toBe("1"));
      expect(new URLSearchParams(locationSearch).get("page")).toBeNull();
    });

    it("ignores days left over from a custom range no longer chosen", async () => {
      const requests = recordSessionRequests();
      renderSessions(["/?from=2026-12-07&to=2026-12-08"]);

      await screen.findByRole("button", { name: /^Status:/ });
      await waitFor(() => expect(requests.count()).toBeGreaterThan(0));
      expect(requests.lastFilter()).toBeUndefined();
      expect(screen.queryByRole("button", { name: "Clear filters" })).not.toBeInTheDocument();
    });

    describe("recorded", () => {
      it("is offered on a paid edition", async () => {
        setEdition("cloud");
        const requests = recordSessionRequests();
        renderSessions();

        await pick(/^Recorded:/, "Yes");

        await waitFor(() =>
          expect(requests.lastFilter()).toEqual([buildCondition("recorded", "bool", true)]),
        );
      });

      it("is neither offered nor sent on community", async () => {
        const requests = recordSessionRequests();
        renderSessions(["/?recorded=yes"]);

        await screen.findByRole("button", { name: /^Status:/ });
        expect(screen.queryByRole("button", { name: /^Recorded:/ })).not.toBeInTheDocument();
        await waitFor(() => expect(requests.count()).toBeGreaterThan(0));
        expect(requests.lastFilter()).toBeUndefined();
      });
    });

    describe("clear filters", () => {
      it.each(["/", "/?search=%20%20"])("is hidden while no filter is on at %s", async (url) => {
        recordSessionRequests();
        renderSessions([url]);

        await screen.findByRole("button", { name: /^Status:/ });
        expect(screen.queryByRole("button", { name: "Clear filters" })).not.toBeInTheDocument();
      });

      it("removes every filter", async () => {
        const user = userEvent.setup();
        const requests = recordSessionRequests();
        renderSessions(["/?search=root&auth=failed&started=7d"]);

        const clear = await screen.findByRole("button", { name: "Clear filters" });
        const before = requests.count();
        await user.click(clear);

        await waitFor(() => expect(requests.lastFilter()).toBeUndefined());
        expect(requests.filtersSince(before)).toEqual([undefined]);
        expect(screen.getByRole("searchbox", { name: "Filter sessions by login" })).toHaveValue("");
        expect(screen.queryByRole("button", { name: "Clear filters" })).not.toBeInTheDocument();
      });
    });

    it("says no session matches when the filters leave none", async () => {
      recordSessionRequests([]);
      renderSessions(["/?auth=failed"]);

      expect(
        await screen.findByText("No sessions match these filters"),
      ).toBeInTheDocument();
    });
  });
});

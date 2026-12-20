import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, it, expect, vi, beforeEach } from "vitest";
import type { Device, Session } from "@/client";
import { server, jsonWithTotal } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import RecentSessionsTable from "../RecentSessionsTable";

const mockNavigate = vi.hoisted(() => vi.fn());

vi.mock("react-router-dom", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-router-dom")>();
  return { ...actual, useNavigate: () => mockNavigate };
});

function makeSession(overrides: Partial<Session> = {}): Session {
  return {
    uid: "session-1",
    device_uid: "device-1",
    device: {
      uid: "device-1",
      name: "my-device",
      online: true,
      info: { id: "ubuntu" },
    } as Device,
    tenant_id: "tenant-1",
    username: "root",
    ip_address: "192.168.1.1",
    started_at: "2024-01-01T00:00:00Z",
    last_seen: "2024-01-01T00:01:00Z",
    active: false,
    authenticated: true,
    recorded: false,
    position: { latitude: 0, longitude: 0 },
    events: { types: ["pty-req", "shell"], seats: [0], first: "pty-req" },
    web: true,
    intent: "",
    client_name: "",
    ...overrides,
  };
}

function mockSessionsHandler(sessions: Session[] = [], total?: number) {
  return () => jsonWithTotal(sessions, total);
}

function renderTable() {
  return render(<RecentSessionsTable />, {
    wrapper: createTestWrapper({ initialEntries: ["/"] }),
  });
}

describe("RecentSessionsTable", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    server.use(http.get("*/api/sessions", mockSessionsHandler()));
  });

  it("links View all, the row and the device chip", async () => {
    const user = userEvent.setup();
    server.use(
      http.get("*/api/sessions", () =>
        jsonWithTotal([makeSession({ uid: "s-1" })]),
      ),
    );
    renderTable();

    await waitFor(() => {
      expect(screen.getByText("root")).toBeInTheDocument();
    });

    expect(screen.getByRole("link", { name: /view all/i })).toHaveAttribute(
      "href",
      "/sessions",
    );
    expect(screen.getByRole("link", { name: /my-device/ })).toHaveAttribute(
      "href",
      "/devices/device-1",
    );

    await user.click(screen.getByText("root"));
    expect(mockNavigate).toHaveBeenCalledWith("/sessions/s-1");
  });

  it("shows loading message while fetching", () => {
    server.use(http.get("*/api/sessions", () => new Promise(() => {})));
    renderTable();
    expect(screen.getByText(/loading sessions/i)).toBeInTheDocument();
  });

  it("renders error callout on fetch failure", async () => {
    server.use(
      http.get("*/api/sessions", () => HttpResponse.json({}, { status: 500 })),
    );
    renderTable();
    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeInTheDocument();
    });
  });

  it("shows empty message when no sessions", async () => {
    renderTable();
    await waitFor(() => {
      expect(screen.getByText("No recent sessions")).toBeInTheDocument();
    });
  });

  it("renders warning icon for unauthenticated sessions", async () => {
    server.use(
      http.get("*/api/sessions", () =>
        jsonWithTotal([makeSession({ authenticated: false })]),
      ),
    );
    renderTable();
    await waitFor(() => {
      expect(screen.getByTitle("Not authenticated")).toBeInTheDocument();
    });
  });

  it("renders session type badge", async () => {
    server.use(
      http.get("*/api/sessions", () =>
        jsonWithTotal([
          makeSession({
            events: {
              types: ["pty-req", "shell"],
              seats: [0],
              first: "pty-req",
            },
          }),
        ]),
      ),
    );
    renderTable();
    await waitFor(() => {
      expect(screen.getByText("shell")).toBeInTheDocument();
    });
  });
});

import { render, screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import { getStatusDevicesQueryKey, type Session } from "@/client";
import { useMissionsStore } from "@/stores/missionsStore";
import { mockAccessPolicy, mockSession } from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestQueryClient, createTestWrapper } from "@/tests/wrapper";
import MissionCard from "../MissionCard";

let registered = 0;
let sessions: Session[] = [];

beforeEach(() => {
  registered = 0;
  sessions = [];
  useMissionsStore.setState({ done: {}, hidden: {} });
  seedAuthStore({ role: "owner" });
  server.use(
    http.get("*/api/stats", () =>
      HttpResponse.json({ registered_devices: registered }),
    ),
    http.get("*/api/sessions", () => jsonWithTotal(sessions)),
    http.get("*/api/devices", () => jsonWithTotal([])),
    http.get("*/api/access-policies", () =>
      HttpResponse.json([mockAccessPolicy()]),
    ),
    ...defaultHandlers,
  );
});

function renderCard(queryClient = createTestQueryClient()) {
  render(<MissionCard current={false} onClick={() => {}} />, {
    wrapper: createTestWrapper({
      queryClient,
      initialEntries: ["/dashboard"],
    }),
  });
  return queryClient;
}

describe("MissionCard", () => {
  it("shows the next mission and does not cheer for what was already done", async () => {
    registered = 1;
    renderCard();

    expect(
      await screen.findByText("Open a terminal in the browser"),
    ).toBeInTheDocument();
    expect(screen.getByText("1/6")).toBeInTheDocument();
    expect(screen.queryByText("Mission done!")).not.toBeInTheDocument();
  });

  it("cheers when a mission gets done while the user is there", async () => {
    const queryClient = renderCard();
    expect(await screen.findByText("0/6")).toBeInTheDocument();

    registered = 1;
    await queryClient.invalidateQueries({
      queryKey: getStatusDevicesQueryKey(),
    });

    expect(await screen.findByText("Mission done!")).toBeInTheDocument();
    expect(screen.getByText("Add your first device")).toBeInTheDocument();
  });

  it("keeps a mission done after the session that proved it is gone", async () => {
    useMissionsStore.setState({ done: { "tenant-456": ["terminal"] } });
    registered = 1;
    renderCard();
    expect(
      await screen.findByText("Connect from your own terminal"),
    ).toBeInTheDocument();
  });

  it("tells a browser session from one of the user's own client", async () => {
    registered = 1;
    sessions = [mockSession({ web: false })];
    renderCard();
    expect(await screen.findByText("2/6")).toBeInTheDocument();
    expect(
      screen.getByText("Open a terminal in the browser"),
    ).toBeInTheDocument();
  });
});

import { render, screen, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import { getStatusDevicesQueryKey } from "@/client";
import { mockDevice, mockNamespace } from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestQueryClient, createTestWrapper } from "@/tests/wrapper";
import Home from "../Home";

let registered = 0;

beforeEach(() => {
  registered = 0;
  seedAuthStore();
  server.use(
    http.get("*/api/namespaces/api-key", () => HttpResponse.json([])),
    http.get("*/api/namespaces/provisioning-key", () => jsonWithTotal([])),
    http.get("*/api/stats", () =>
      HttpResponse.json({
        registered_devices: registered,
        online_devices: registered,
        pending_devices: 0,
      }),
    ),
    ...defaultHandlers,
    http.get("*/api/namespaces", () => jsonWithTotal([mockNamespace()])),
    http.get("*/api/devices", () => jsonWithTotal([])),
    http.get("*/api/sessions", () => jsonWithTotal([])),
  );
});

function renderHome(queryClient = createTestQueryClient()) {
  render(<Home />, {
    wrapper: createTestWrapper({
      queryClient,
      initialEntries: ["/dashboard"],
    }),
  });
  return queryClient;
}

describe("friendly Home", () => {
  it("starts an account with no device on the steps, and keeps them once one is in", async () => {
    const queryClient = renderHome();
    expect(
      await screen.findByRole("heading", { name: /Welcome/ }),
    ).toBeInTheDocument();

    registered = 1;
    await queryClient.invalidateQueries({
      queryKey: getStatusDevicesQueryKey(),
    });
    await waitFor(() =>
      expect(
        queryClient.getQueryData(getStatusDevicesQueryKey()),
      ).toMatchObject({ registered_devices: 1 }),
    );

    expect(
      screen.getByRole("heading", { name: /Welcome/ }),
    ).toBeInTheDocument();
  });

  it("shows how the devices are doing once there is one", async () => {
    registered = 1;
    renderHome();
    expect(
      await screen.findByText("Your device is online."),
    ).toBeInTheDocument();
  });

  it("counts the devices waiting to join and leads to them", async () => {
    registered = 1;
    server.use(
      http.get("*/api/devices", ({ request }) =>
        new URL(request.url).searchParams.get("status") === "pending"
          ? jsonWithTotal([mockDevice({ status: "pending" })], 3)
          : jsonWithTotal([]),
      ),
    );
    renderHome();

    expect(
      await screen.findByText("3 devices are waiting for your approval"),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Review" })).toHaveAttribute(
      "href",
      "/devices/pending",
    );
  });
});

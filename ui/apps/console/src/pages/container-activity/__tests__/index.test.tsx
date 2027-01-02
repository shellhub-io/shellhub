import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import type { ContainerActivity } from "@/client";
import {
  mockContainerActivity,
  mockDevice,
  mockNamespace,
} from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore, VALID_JWT } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import ContainerActivityPage from "../index";

let queries: URLSearchParams[];

function renderPage(rows: ContainerActivity[]) {
  server.use(
    http.get("*/api/container-activities", ({ request }) => {
      queries.push(new URL(request.url).searchParams);
      return jsonWithTotal(rows);
    }),
  );
  render(<ContainerActivityPage />, {
    wrapper: createTestWrapper({ initialEntries: ["/"] }),
  });
}

beforeEach(() => {
  queries = [];
  seedAuthStore();
  server.use(
    http.get("*/api/namespaces/api-key", () => HttpResponse.json([])),
    ...defaultHandlers,
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(mockNamespace()),
    ),
    http.get("*/api/auth/token/:tenant", () =>
      HttpResponse.json({ token: VALID_JWT, role: "owner" }),
    ),
    http.get("*/api/devices", () =>
      HttpResponse.json([mockDevice({ uid: "d1", name: "server-1" })]),
    ),
  );
});

describe("ContainerActivityPage", () => {
  it("says what was done, where and how it went", async () => {
    renderPage([
      mockContainerActivity(),
      mockContainerActivity({
        id: "a2",
        container_name: "payroll-db-1",
        command: "psql",
        outcome: "refused",
        refusal: "no container policy lets them view it",
      }),
      mockContainerActivity({
        id: "a3",
        action: "image pull",
        target: "nginx:1.29",
        command: "",
        container_id: "",
        container_name: "",
        outcome: "failed",
      }),
      mockContainerActivity({
        id: "a4",
        container_name: "",
        ended_at: null,
        command: "sh",
      }),
    ]);

    const done = await screen.findByRole("row", { name: /ls -l \/data/ });
    expect(within(done).getByText("shop-web-1")).toBeInTheDocument();
    expect(within(done).getByText("server-1")).toBeInTheDocument();

    const refused = screen.getByRole("row", { name: /payroll-db-1/ });
    expect(within(refused).getByText("Refused")).toBeInTheDocument();
    expect(
      within(refused).getByText("no container policy lets them view it"),
    ).toBeInTheDocument();

    const failed = screen.getByRole("row", { name: /nginx:1.29/ });
    expect(within(failed).getByText("Failed")).toBeInTheDocument();

    const open = screen.getByRole("row", { name: /No end recorded/ });
    expect(within(open).getByText("4c01db0b339c")).toBeInTheDocument();
  });

  it("asks the server for what the filters say", async () => {
    const user = userEvent.setup();
    renderPage([mockContainerActivity()]);
    await screen.findByText("shop-web-1");

    await user.click(screen.getByRole("tab", { name: "Refused" }));
    await user.type(
      screen.getByLabelText("Search activity by container name"),
      "shop",
    );

    await user.click(screen.getByRole("button", { name: /^device: any/i }));
    await user.click(await screen.findByRole("button", { name: "server-1" }));
    await user.click(screen.getByRole("button", { name: /^operation: any/i }));
    await user.click(screen.getByRole("button", { name: "Exec" }));
    expect(
      screen.getByRole("button", { name: "Device: server-1" }),
    ).toBeInTheDocument();

    await waitFor(() => {
      const last = queries.at(-1);
      expect(last?.get("filters[device_uid][eq]")).toBe("d1");
      expect(last?.get("filters[operation][eq]")).toBe("exec");
      expect(last?.get("filters[outcome][eq]")).toBe("refused");
      expect(last?.get("filters[container_name][contains]")).toBe("shop");
    });
  });
});

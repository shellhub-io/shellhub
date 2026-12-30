import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import { useTerminalStore } from "@/stores/terminalStore";
import { mockDevice } from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import Containers from "../Containers";

beforeEach(() => {
  useTerminalStore.setState({ sessions: [], reconnectTarget: null });
  seedAuthStore();
  server.use(
    ...defaultHandlers,
    http.get("*/api/containers", ({ request }) =>
      new URL(request.url).searchParams.get("status") === "pending"
        ? jsonWithTotal([
            mockDevice({ uid: "new", name: "redis", status: "pending" }),
          ])
        : jsonWithTotal([mockDevice({ uid: "db", name: "postgres" })]),
    ),
  );
});

describe("friendly Containers", () => {
  it("connects to an accepted container from its tile", async () => {
    const user = userEvent.setup();
    render(<Containers />, {
      wrapper: createTestWrapper({ initialEntries: ["/containers"] }),
    });

    await user.click(
      await screen.findByRole("button", { name: "Connect to postgres" }),
    );

    expect(useTerminalStore.getState().reconnectTarget).toMatchObject({
      deviceUid: "db",
    });
  });

  it("offers a review instead of a connection for a pending container", async () => {
    const user = userEvent.setup();
    render(<Containers />, {
      wrapper: createTestWrapper({ initialEntries: ["/containers"] }),
    });

    await user.click(await screen.findByRole("tab", { name: "Pending" }));

    expect(await screen.findByRole("link", { name: "Review" })).toHaveAttribute(
      "href",
      "/containers/new",
    );
    expect(
      screen.queryByRole("button", { name: /connect to/i }),
    ).not.toBeInTheDocument();
  });
});

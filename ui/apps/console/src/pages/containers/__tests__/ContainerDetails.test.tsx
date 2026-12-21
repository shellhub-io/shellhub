import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import React from "react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import type { Device } from "@/client";
import {
  mockContainer as mockContainerFactory,
  mockNamespace,
} from "@/tests/factories";
import { connectDialogHandlers } from "@/tests/handlers";
import { server, jsonWithTotal } from "@/tests/msw";
import { seedAuthStore, VALID_JWT } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";

vi.mock("@/components/common/CopyButton", async () => ({
  default: (await import("@/tests/mocks")).MockCopyButton,
}));

vi.mock("@/components/common/RestrictedAction", () => ({
  default: ({ children }: { children: React.ReactNode }) => children,
}));

const mockNavigate = vi.fn();

vi.mock("react-router-dom", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-router-dom")>();
  return {
    ...actual,
    useParams: () => ({ uid: "test-uid" }),
    useNavigate: () => mockNavigate,
  };
});

import TerminalManager from "@/components/terminal/TerminalManager";
import ContainerDetails from "@/pages/ContainerDetails";
import { useTerminalStore } from "@/stores/terminalStore";

function makeContainer(overrides: Partial<Device> = {}): Device {
  return mockContainerFactory({
    uid: "test-uid",
    name: "my-container",
    status: "accepted",
    online: true,
    last_seen: "2024-01-15T10:00:00.000Z",
    created_at: "2023-06-01T08:00:00.000Z",
    info: {
      id: "alpine",
      pretty_name: "Alpine Linux 3.19",
      arch: "x86_64",
      platform: "docker",
      version: "0.14.0",
    },
    ...overrides,
  });
}

function setContainer(overrides: Partial<Device> = {}) {
  const container = makeContainer(overrides);
  server.use(
    http.get("*/api/containers/:uid", () => HttpResponse.json(container)),
    http.get("*/api/devices/:uid", () => HttpResponse.json(container)),
  );
}

function renderPage() {
  return render(<ContainerDetails />, {
    wrapper: createTestWrapper({ initialEntries: ["/containers/test-uid"] }),
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  seedAuthStore();
  useTerminalStore.setState({ sessions: [], reconnectTarget: null });
  server.use(
    http.get("*/api/containers/:uid", () => HttpResponse.json(null)),
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(mockNamespace()),
    ),
    http.get("*/api/auth/token/:tenant", () =>
      HttpResponse.json({ token: VALID_JWT, role: "owner" }),
    ),
    http.get("*/api/tags", () => HttpResponse.json([])),
    http.get("*/api/devices", () => jsonWithTotal([])),
    http.get("*/api/containers", () => jsonWithTotal([])),
    http.patch(
      "*/api/containers/:uid/:status",
      () => new HttpResponse(null, { status: 200 }),
    ),
    http.delete(
      "*/api/containers/:uid",
      () => new HttpResponse(null, { status: 200 }),
    ),
    http.put(
      "*/api/containers/:uid",
      () => new HttpResponse(null, { status: 204 }),
    ),
    http.post("*/api/tags", () => new HttpResponse(null, { status: 204 })),
    http.post(
      "*/api/containers/:uid/tags/:name",
      () => new HttpResponse(null, { status: 204 }),
    ),
    http.delete(
      "*/api/containers/:uid/tags/:name",
      () => new HttpResponse(null, { status: 204 }),
    ),
  );
  mockNavigate.mockReset();
});

describe("ContainerDetails", () => {
  it("names the container it replaced and when", async () => {
    setContainer({
      replaced: {
        uid: "old-container-uid",
        name: "old-container",
        at: "2026-01-02T03:04:05Z",
      },
    });
    renderPage();

    expect(
      await screen.findByRole("definition", { name: "Replaced" }),
    ).toHaveTextContent(
      "old-container (old-container-uid) on Jan 2, 2026, 03:04",
    );
  });

  describe("loading and missing states", () => {
    it("tells the user the container is missing when the query fails", async () => {
      server.use(
        http.get("*/api/containers/:uid", () =>
          HttpResponse.json({}, { status: 404 }),
        ),
      );
      renderPage();
      expect(
        await screen.findByText("Container not found"),
      ).toBeInTheDocument();
    });

    it("tells the user the container is missing when the query returns none", async () => {
      renderPage();
      expect(
        await screen.findByText("Container not found"),
      ).toBeInTheDocument();
    });
  });

  describe("container data", () => {
    beforeEach(() => {
      setContainer();
    });

    it("renders the container's fields, including the SSHID and online status", async () => {
      renderPage();
      expect(
        await screen.findByRole("heading", { name: "my-container" }),
      ).toBeInTheDocument();
      expect(screen.getByText("aa:bb:cc:dd:ee:ff")).toBeInTheDocument();
      expect(screen.getByText("Alpine Linux 3.19")).toBeInTheDocument();
      expect(
        await screen.findByText("my-namespace.my-container@localhost"),
      ).toBeInTheDocument();
      expect(screen.getByText("Online")).toBeInTheDocument();
    });

    it("offers renaming to a role that may update devices", async () => {
      seedAuthStore({ role: "operator" });
      renderPage();

      expect(
        await screen.findByRole("button", { name: "Rename container" }),
      ).toBeInTheDocument();
    });

    it("hides renaming from an observer", async () => {
      seedAuthStore({ role: "observer" });
      renderPage();
      await screen.findByRole("heading", { name: "my-container" });

      expect(
        screen.queryByRole("button", { name: "Rename container" }),
      ).not.toBeInTheDocument();
    });
  });

  it("renders tag names flattened out of the generated tag objects", async () => {
    setContainer({
      tags: [{ name: "production" }, { name: "edge" }],
    } as unknown as Partial<Device>);
    renderPage();
    expect(await screen.findByText("production")).toBeInTheDocument();
    expect(screen.getByText("edge")).toBeInTheDocument();
  });

  it("hides the SSHID banner for a container that is not accepted", async () => {
    setContainer({ status: "pending" });
    renderPage();
    await screen.findByRole("heading", { name: "my-container" });
    expect(
      screen.queryByText("my-namespace.my-container@localhost"),
    ).not.toBeInTheDocument();
  });

  describe("action buttons", () => {
    it.each([
      ["pending", "Accept", "Accept container"],
      ["pending", "Reject", "Reject container"],
      ["rejected", "Accept", "Accept container"],
      ["rejected", "Remove", "Remove container"],
    ] as const)(
      "on a %s container, %s asks to confirm with the %s dialog",
      async (status, buttonName, dialogName) => {
        const user = userEvent.setup();
        setContainer({ status, online: false });
        renderPage();

        await user.click(
          await screen.findByRole("button", { name: buttonName }),
        );

        expect(
          await screen.findByRole("dialog", { name: dialogName }),
        ).toHaveTextContent("my-container");
      },
    );

    it("asks to confirm a removal from the trash button on an accepted container", async () => {
      const user = userEvent.setup();
      setContainer({ status: "accepted" });
      renderPage();

      await user.click(
        await screen.findByRole("button", { name: "Remove container" }),
      );

      expect(
        await screen.findByRole("dialog", { name: "Remove container" }),
      ).toHaveTextContent("my-container");
    });
  });

  describe("after an action", () => {
    it("goes back to the containers list once the container is removed", async () => {
      const user = userEvent.setup();
      let removedUid: string | undefined;
      server.use(
        http.delete("*/api/containers/:uid", ({ params }) => {
          removedUid = String(params.uid);
          return new HttpResponse(null, { status: 200 });
        }),
      );
      setContainer({ status: "accepted" });
      renderPage();

      await user.click(
        await screen.findByRole("button", { name: "Remove container" }),
      );
      const dialog = await screen.findByRole("dialog", {
        name: "Remove container",
      });
      await user.click(
        within(dialog).getByRole("button", { name: "Remove container" }),
      );

      await waitFor(() =>
        expect(mockNavigate).toHaveBeenCalledWith("/containers"),
      );
      expect(removedUid).toBe("test-uid");
    });

    it("stays on the page once the container is accepted", async () => {
      const user = userEvent.setup();
      let statusPath: string | undefined;
      server.use(
        http.patch("*/api/containers/:uid/:status", ({ params }) => {
          statusPath = `${String(params.uid)}/${String(params.status)}`;
          return new HttpResponse(null, { status: 200 });
        }),
      );
      setContainer({ status: "pending", online: false });
      renderPage();

      await user.click(await screen.findByRole("button", { name: "Accept" }));
      const dialog = await screen.findByRole("dialog", {
        name: "Accept container",
      });
      const confirm = within(dialog).getByRole("button", {
        name: "Accept container",
      });
      await waitFor(() => expect(confirm).toBeEnabled());
      await user.click(confirm);

      await waitFor(() => expect(dialog).not.toBeInTheDocument());
      expect(statusPath).toBe("test-uid/accept");
      expect(mockNavigate).not.toHaveBeenCalled();
    });
  });

  it("opens the connect dialog when the link asks to connect", async () => {
    server.use(
      http.get("*/api/namespaces", () => jsonWithTotal([mockNamespace()])),
      ...connectDialogHandlers,
    );
    setContainer();

    render(
      <>
        <ContainerDetails />
        <TerminalManager />
      </>,
      {
        wrapper: createTestWrapper({
          initialEntries: ["/containers/test-uid?connect=true"],
        }),
      },
    );

    expect(
      await screen.findByRole("dialog", { name: "Connect" }),
    ).toBeInTheDocument();
  });
});

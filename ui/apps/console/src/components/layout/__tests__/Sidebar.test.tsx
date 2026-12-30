import { render, screen, within } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router-dom";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { getConfig, defaultConfig } from "@/env";
import { mockNamespace } from "@/tests/factories";
import { server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import Sidebar from "../Sidebar";

async function renderSidebar(legacy: boolean) {
  let served: () => void;
  const namespaceServed = new Promise<void>((resolve) => (served = resolve));
  server.use(
    http.get("*/api/namespaces/:tenant", () => {
      served();
      return HttpResponse.json(
        mockNamespace({
          settings: {
            session_record: false,
            connection_announcement: "",
            legacy,
            require_verified_device_key: false,
          },
        }),
      );
    }),
  );
  render(
    <MemoryRouter>
      <Sidebar expanded />
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
  await namespaceServed;
}

beforeEach(() => {
  vi.clearAllMocks();
  seedAuthStore();
});

describe("Sidebar", () => {
  it("offers the identity pages only in a new namespace", async () => {
    await renderSidebar(false);

    const ssh = within(await screen.findByRole("group", { name: "SSH" }));
    expect(
      await ssh.findByRole("link", { name: /access policies/i }),
    ).toBeInTheDocument();
    expect(
      ssh.getByRole("link", { name: /ssh identities/i }),
    ).toBeInTheDocument();
  });

  it("hides the identity pages in a legacy namespace, where nothing reads them", async () => {
    await renderSidebar(true);

    expect(
      await screen.findByRole("link", { name: /public keys/i }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: /access policies/i }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: /ssh identities/i }),
    ).not.toBeInTheDocument();
  });

  it("groups the legacy key pages under SSH", async () => {
    await renderSidebar(true);

    await screen.findByRole("link", { name: /public keys/i });
    const ssh = screen.getByRole("group", { name: "SSH" });
    expect(
      within(ssh).getByRole("link", { name: /public keys/i }),
    ).toBeInTheDocument();
    expect(screen.queryByText("Security")).not.toBeInTheDocument();
  });

  it("keeps hiding the legacy pages in a new namespace", async () => {
    await renderSidebar(false);

    await screen.findByRole("link", { name: /ssh identities/i });
    expect(
      screen.queryByRole("link", { name: /public keys/i }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: /firewall rules/i }),
    ).not.toBeInTheDocument();
  });

  describe("with web endpoints on", () => {
    beforeEach(() => {
      vi.mocked(getConfig).mockReturnValue({
        ...defaultConfig,
        edition: "cloud",
        webEndpoints: true,
      });
    });

    afterEach(() => {
      vi.mocked(getConfig).mockReturnValue(defaultConfig);
    });

    it("links web endpoints for a role that may connect to devices", async () => {
      seedAuthStore({ role: "operator" });
      await renderSidebar(true);

      expect(
        await screen.findByRole("link", { name: /web endpoints/i }),
      ).toBeInTheDocument();
    });

    it("hides web endpoints from a role that may not connect to devices", async () => {
      seedAuthStore({ role: "observer" });
      await renderSidebar(true);

      await screen.findByRole("link", { name: /public keys/i });
      expect(
        screen.queryByRole("link", { name: /web endpoints/i }),
      ).not.toBeInTheDocument();
    });

    const containersGroup = () =>
      within(screen.getByRole("group", { name: "Containers" }));

    it("links the hosts and containers for every role", async () => {
      seedAuthStore({ role: "observer" });
      await renderSidebar(true);

      expect(
        await screen.findByRole("link", { name: "Hosts" }),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("link", { name: "Containers" }),
      ).toBeInTheDocument();
      expect(
        containersGroup().queryByRole("link", { name: "Access Policies" }),
      ).not.toBeInTheDocument();
    });

    it("links the containers' access policies for who manages policies", async () => {
      seedAuthStore({ role: "owner" });
      await renderSidebar(true);

      await screen.findByRole("link", { name: "Hosts" });
      expect(
        containersGroup().getByRole("link", { name: "Access Policies" }),
      ).toHaveAttribute("href", "/container-policies");
    });
  });
});

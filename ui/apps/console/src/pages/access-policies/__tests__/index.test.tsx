import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import type { AccessPolicy } from "@/client";
import { useInterfaceStore } from "@/stores/interfaceStore";
import { mockAccessPolicy, mockNamespace, mockTag } from "@/tests/factories";
import { server } from "@/tests/msw";
import { seedAuthStore, VALID_JWT } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import AccessPolicies from "../index";

function renderPage() {
  return render(<AccessPolicies />, {
    wrapper: createTestWrapper({ initialEntries: ["/"] }),
  });
}

function renderList(policies: AccessPolicy[]) {
  server.use(
    http.get("*/api/access-policies", () => HttpResponse.json(policies)),
  );
  return renderPage();
}

beforeEach(() => {
  vi.clearAllMocks();
  seedAuthStore();
  server.use(
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(mockNamespace()),
    ),
    http.get("*/api/auth/token/:tenant", () =>
      HttpResponse.json({ token: VALID_JWT, role: "owner" }),
    ),
    http.get("*/api/service-accounts", () => HttpResponse.json([])),
    http.delete(
      "*/api/access-policies/:id",
      () => new HttpResponse(null, { status: 204 }),
    ),
  );
});

describe("AccessPolicies", () => {
  it.each([
    {
      devices: "All devices",
      filter: { all: true, tags: [] },
      hidden: [],
    },
    {
      devices: "production",
      filter: { all: false, tags: [mockTag({ name: "production" })] },
      hidden: ["All devices"],
    },
    {
      devices: "No devices",
      filter: { all: false, tags: [] },
      hidden: ["All devices"],
    },
  ])("shows $devices for its filter", async ({ devices, filter, hidden }) => {
    renderList([mockAccessPolicy({ name: "rule", filter })]);

    const row = await screen.findByRole("row", { name: /rule/ });
    expect(within(row).getByText(devices)).toBeInTheDocument();
    for (const text of hidden) {
      expect(within(row).queryByText(text)).not.toBeInTheDocument();
    }
  });

  it("puts the row actions in a menu without opening the policy behind it", async () => {
    const user = userEvent.setup();
    renderList([mockAccessPolicy({ id: "p1", name: "all" })]);

    await user.click(
      await screen.findByRole("button", { name: /actions for all/i }),
    );

    const menu = screen.getByRole("menu");
    expect(
      within(menu).getByRole("menuitem", { name: /edit/i }),
    ).toBeInTheDocument();
    expect(
      within(menu).getByRole("menuitem", { name: /delete/i }),
    ).toBeInTheDocument();

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();

    await user.keyboard("{Escape}");
    await user.click(screen.getByText("all"));
    expect(
      await screen.findByRole("dialog", { name: "Edit access policy" }),
    ).toBeInTheDocument();
  });
});

describe("AccessPolicies — list error", () => {
  it("does not show the empty-namespace splash when the list fails to load", async () => {
    server.use(
      http.get("*/api/access-policies", () =>
        HttpResponse.json({}, { status: 500 }),
      ),
    );
    renderPage();

    await screen.findByRole("alert");
    expect(screen.queryByText("Subject-based")).not.toBeInTheDocument();
  });
});

describe("AccessPolicies in the friendly interface", () => {
  beforeEach(() => useInterfaceStore.getState().setInterface("friendly"));
  afterEach(() => useInterfaceStore.getState().setInterface("classic"));

  it("finds a policy by a login it names", async () => {
    const user = userEvent.setup();
    renderList([
      mockAccessPolicy({ id: "p1", name: "Support", logins: ["root"] }),
      mockAccessPolicy({ id: "p2", name: "Releases", logins: ["deploy"] }),
    ]);

    await user.type(
      await screen.findByRole("searchbox", { name: "Search access policies" }),
      "deploy",
    );

    expect(screen.getByText("Releases")).toBeInTheDocument();
    expect(screen.queryByText("Support")).not.toBeInTheDocument();
  });
});

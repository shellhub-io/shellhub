import { describe, it, expect, vi, beforeEach } from "vitest";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import React from "react";
import { http, HttpResponse } from "msw";
import { server, jsonWithTotal } from "@/tests/msw";
import { createTestQueryClient, createTestWrapper } from "@/tests/wrapper";
import {
  mockDevice,
  mockLegacyNamespace,
  mockNamespace,
  mockProvisioningKey,
  mockProvisioningKeyEvent,
  mockStats,
  mockTag,
} from "@/tests/factories";
import { connectDialogHandlers } from "@/tests/handlers";
import { decodeB64url } from "@/tests/decodeB64url";
import { seedAuthStore, VALID_JWT } from "@/tests/seedAuthStore";
import { NamespaceModeProbe } from "@/tests/NamespaceModeProbe";
import TerminalManager from "@/components/terminal/TerminalManager";
import { useTerminalStore } from "@/stores/terminalStore";
import { useDeviceColumnsStore } from "@/stores/deviceColumnsStore";
import Devices from "../index";

vi.mock("@/hooks/useDebouncedValue", () => ({
  useDebouncedValue: <T,>(value: T) => value,
}));

vi.mock("@/components/common/CopyButton", async () => ({
  default: (await import("@/tests/mocks")).MockCopyButton,
}));

vi.mock("@/components/common/PageHeader", () => ({
  default: ({
    title,
    children,
  }: {
    title: string;
    children?: React.ReactNode;
  }) => (
    <div>
      <h1>{title}</h1>
      {children}
    </div>
  ),
}));

vi.mock("@/components/common/PlatformBadge", () => ({
  default: ({ platform }: { platform: string }) => <span>{platform}</span>,
}));

vi.mock("@/utils/date", () => ({
  formatRelative: () => "just now",
  formatDateFull: () => "Jan 15, 2024",
}));

vi.mock("@/components/ManageTagsModal", () => ({
  default: ({
    open,
    onTagRenamed,
    onTagDeleted,
  }: {
    open: boolean;
    onTagRenamed: (oldName: string, newName: string) => void;
    onTagDeleted: (tag: string) => void;
  }) => (
    <div>
      {open && <div role="dialog" aria-label="Manage tags" />}
      <button
        type="button"
        onClick={() => onTagRenamed("serial", "serial-number")}
      >
        Rename serial
      </button>
      <button type="button" onClick={() => onTagDeleted("serial")}>
        Delete serial
      </button>
    </div>
  ),
}));

vi.mock("@/components/common/TagsPopover", () => ({
  default: ({ tags }: { tags: string[] }) => (
    <span>{tags.length > 0 ? tags.join(", ") : "No tags"}</span>
  ),
}));

vi.mock("@/components/common/RestrictedAction", () => ({
  default: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

const mockNavigate = vi.fn();
vi.mock("react-router-dom", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-router-dom")>();
  return { ...actual, useNavigate: () => mockNavigate };
});

function renderPage(
  initialEntries: string[] = ["/"],
  queryClient = createTestQueryClient(),
) {
  return render(
    <>
      <Devices />
      <NamespaceModeProbe />
    </>,
    {
      wrapper: createTestWrapper({ initialEntries, queryClient }),
    },
  );
}

let lastDevicesUrl: URL | null;

function setDevices(devices: ReturnType<typeof mockDevice>[], total?: number) {
  server.use(
    http.get("*/api/devices", ({ request }) => {
      lastDevicesUrl = new URL(request.url);
      return jsonWithTotal(devices, total ?? devices.length);
    }),
  );
}

function serveLegacyNamespace() {
  server.use(
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(mockLegacyNamespace()),
    ),
  );
}

function serveRegistrations(statuses: ("pending" | "rejected")[]) {
  server.use(
    http.get("*/api/devices/tenant-registrations", () =>
      jsonWithTotal(
        statuses.map((status, i) =>
          mockProvisioningKeyEvent({
            id: `registration-${i}`,
            device_uid: `uid-${i}`,
            device_status: status,
          }),
        ),
      ),
    ),
  );
}

function servePendingDevices(count: number) {
  server.use(
    http.get("*/api/stats", () =>
      HttpResponse.json(mockStats({ pending_devices: count })),
    ),
  );
}

function serveKeys(keys: ReturnType<typeof mockProvisioningKey>[]) {
  server.use(
    http.get("*/api/namespaces/provisioning-key", () => jsonWithTotal(keys)),
  );
}

function requestedTags(): string[] {
  const filter = lastDevicesUrl?.searchParams.get("filter");
  if (!filter) return [];
  const parsed = JSON.parse(atob(filter)) as {
    params: { name: string; value?: unknown };
  }[];
  const tagFilter = parsed.find((f) => f.params.name === "tags.name");
  return (tagFilter?.params.value as string[] | undefined) ?? [];
}

type FilterNode = {
  type: string;
  params: { name: string; operator?: string; value?: unknown };
};

function requestedFilter(): FilterNode[] {
  const filter = lastDevicesUrl?.searchParams.get("filter");
  if (!filter) return [];
  const flatten = (nodes: FilterNode[]): FilterNode[] =>
    nodes.flatMap((node) =>
      node.type === "group"
        ? flatten(node.params as unknown as FilterNode[])
        : [node],
    );
  return flatten(decodeB64url(filter) as FilterNode[]);
}

function cleanupAndSwitchTenant() {
  cleanup();
  seedAuthStore({ tenant: "another-tenant" });
}

function cleanupAndRender() {
  cleanup();
  renderPage();
}

function linkTargets() {
  return screen.queryAllByRole("link").map((link) => link.getAttribute("href"));
}

async function settle(
  queryClient: ReturnType<typeof createTestQueryClient>,
  mode: string,
) {
  await screen.findByText(`mode: ${mode}`);
  await waitFor(() => expect(queryClient.isFetching()).toBe(0));
}

beforeEach(() => {
  vi.clearAllMocks();
  lastDevicesUrl = null;
  seedAuthStore();
  useDeviceColumnsStore.setState({ byScope: {}, hiddenByScope: {} });
  useTerminalStore.setState({ sessions: [], reconnectTarget: null });
  setDevices([]);
  server.use(
    http.get("*/api/namespaces/provisioning-key", () => jsonWithTotal([])),
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(mockNamespace()),
    ),
    http.get("*/api/namespaces", () => jsonWithTotal([mockNamespace()])),
    http.get("*/api/stats", () => HttpResponse.json(mockStats())),
    http.get("*/api/devices/tenant-registrations", () => jsonWithTotal([])),
    http.get("*/api/tags", () =>
      jsonWithTotal([mockTag({ name: "edge" }), mockTag({ name: "prod" })]),
    ),
    http.get("*/api/auth/token/:tenant", () =>
      HttpResponse.json({ token: VALID_JWT, role: "owner" }),
    ),
    http.post("*/api/tags", () => new HttpResponse(null, { status: 204 })),
    http.post(
      "*/api/devices/:uid/tags/:name",
      () => new HttpResponse(null, { status: 204 }),
    ),
    http.delete(
      "*/api/devices/:uid/tags/:name",
      () => new HttpResponse(null, { status: 204 }),
    ),
  );
  mockNavigate.mockReset();
});

describe("Devices list", () => {
  it("labels no status tab in a new namespace", async () => {
    const queryClient = createTestQueryClient();
    renderPage(["/"], queryClient);

    await settle(queryClient, "new");
    expect(screen.queryByText("Accepted")).not.toBeInTheDocument();
  });

  it("labels no status tab in a legacy namespace", async () => {
    serveLegacyNamespace();
    const queryClient = createTestQueryClient();
    renderPage(["/"], queryClient);

    await settle(queryClient, "legacy");
    expect(screen.queryByText("Accepted")).not.toBeInTheDocument();
  });

  it("navigates to device detail on row click", async () => {
    const user = userEvent.setup();
    setDevices([mockDevice({ uid: "uid-abc", name: "clickable" })], 1);
    renderPage();
    await user.click(await screen.findByText("clickable"));
    expect(mockNavigate).toHaveBeenCalledWith("/devices/uid-abc");
  });

  it("opens the connect dialog from a row's Connect", async () => {
    const user = userEvent.setup();
    server.use(...connectDialogHandlers);
    setDevices([mockDevice({ name: "edge-1", online: true })], 1);
    render(
      <>
        <Devices />
        <TerminalManager />
      </>,
      { wrapper: createTestWrapper({ initialEntries: ["/"] }) },
    );

    await user.click(await screen.findByRole("button", { name: "Connect" }));

    expect(
      await screen.findByRole("dialog", { name: "Connect" }),
    ).toBeInTheDocument();
    expect(mockNavigate).not.toHaveBeenCalled();
  });

  it("forces status=accepted even when the URL asks for another status", async () => {
    renderPage(["/?status=pending"]);
    await waitFor(() => {
      expect(lastDevicesUrl?.searchParams.get("status")).toBe("accepted");
    });
  });

  it("pages forward, and sorting a column re-requests it from the first page", async () => {
    const user = userEvent.setup();
    setDevices([mockDevice({ uid: "uid-abc", name: "paged" })], 25);
    renderPage();

    await user.click(await screen.findByRole("button", { name: "Next page" }));
    await waitFor(() => {
      expect(lastDevicesUrl?.searchParams.get("page")).toBe("2");
    });

    await user.click(screen.getByRole("button", { name: "Sort by Hostname" }));
    await waitFor(() => {
      expect(lastDevicesUrl?.searchParams.get("sort_by")).toBe("name");
    });
    expect(lastDevicesUrl?.searchParams.get("order_by")).toBe("asc");
    expect(lastDevicesUrl?.searchParams.get("page")).toBe("1");
  });
});

describe("Devices empty state", () => {
  it("offers to continue the first-run setup to a member who can accept devices", async () => {
    seedAuthStore({ role: "owner" });
    renderPage();

    expect(
      await screen.findByRole("link", { name: /continue setup/i }),
    ).toHaveAttribute("href", "/dashboard");
  });

  it("leaves the setup link out when the user has several namespaces", async () => {
    seedAuthStore({ role: "owner" });
    server.use(
      http.get("*/api/namespaces", () =>
        jsonWithTotal([
          mockNamespace({ tenant_id: "a" }),
          mockNamespace({ tenant_id: "b" }),
        ]),
      ),
    );
    renderPage();

    expect(await screen.findByText(/no devices found/i)).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: /continue setup/i }),
    ).not.toBeInTheDocument();
  });

  it("leaves the setup link out for a member who cannot accept devices", async () => {
    seedAuthStore({ role: "observer" });
    renderPage();

    expect(await screen.findByText(/no devices found/i)).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: /continue setup/i }),
    ).not.toBeInTheDocument();
  });
});

describe("Devices waiting for approval in a new namespace", () => {
  it("counts the keys' waiting devices and opens onto each key holding one", async () => {
    const user = userEvent.setup();
    servePendingDevices(9);
    serveKeys([
      mockProvisioningKey({
        id: "tenant-only",
        type: "legacy",
        name: "legacy",
        pending_devices: 1,
      }),
      mockProvisioningKey({
        id: "rollout",
        name: "rollout-lab",
        pending_devices: 3,
      }),
      mockProvisioningKey({ id: "idle", name: "idle-key", pending_devices: 0 }),
    ]);
    renderPage();

    await user.click(
      await screen.findByRole("button", { name: /waiting for approval 4/i }),
    );

    expect(
      screen.getByRole("link", { name: /rollout-lab.*3 waiting/i }),
    ).toHaveAttribute("href", "/devices/add/fleet/rollout/activity");
    expect(
      screen.getByRole("link", {
        name: /tenant-only registration.*1 waiting/i,
      }),
    ).toHaveAttribute("href", "/devices/add/fleet/tenant-only/activity");
    expect(screen.queryByText("idle-key")).not.toBeInTheDocument();
  });

  it("never links the tenant ID queue", async () => {
    servePendingDevices(2);
    serveRegistrations(["pending", "pending"]);
    serveKeys([
      mockProvisioningKey({
        id: "tenant-only",
        type: "legacy",
        name: "legacy",
        pending_devices: 2,
      }),
    ]);
    const queryClient = createTestQueryClient();
    renderPage(["/"], queryClient);

    await settle(queryClient, "new");
    expect(linkTargets()).not.toContain("/devices/pending");
  });

  it("offers nothing while no device waits", async () => {
    servePendingDevices(0);
    serveKeys([mockProvisioningKey({ pending_devices: 0 })]);
    const queryClient = createTestQueryClient();
    renderPage(["/"], queryClient);

    await settle(queryClient, "new");
    expect(
      screen.queryByRole("button", { name: /waiting for approval/i }),
    ).not.toBeInTheDocument();
  });

  it("offers nothing to a member who may not accept devices", async () => {
    seedAuthStore({ role: "observer" });
    servePendingDevices(3);
    serveKeys([mockProvisioningKey({ pending_devices: 3 })]);
    const queryClient = createTestQueryClient();
    renderPage(["/"], queryClient);

    await settle(queryClient, "new");
    expect(
      screen.queryByRole("button", { name: /waiting for approval/i }),
    ).not.toBeInTheDocument();
  });
});

describe("Devices waiting for approval in a legacy namespace", () => {
  it("links the tenant ID queue with its count", async () => {
    serveLegacyNamespace();
    serveRegistrations(["pending", "pending", "pending", "rejected"]);
    renderPage();

    expect(
      await screen.findByRole("link", { name: /waiting for approval 3/i }),
    ).toHaveAttribute("href", "/devices/pending");
  });

  it("offers nothing while no registration waits", async () => {
    serveLegacyNamespace();
    serveRegistrations(["rejected"]);
    const queryClient = createTestQueryClient();
    renderPage(["/"], queryClient);

    await settle(queryClient, "legacy");
    expect(linkTargets()).not.toContain("/devices/pending");
  });

  it("offers nothing to a member who may not accept devices", async () => {
    seedAuthStore({ role: "observer" });
    serveLegacyNamespace();
    serveRegistrations(["pending"]);
    const queryClient = createTestQueryClient();
    renderPage(["/"], queryClient);

    await settle(queryClient, "legacy");
    expect(linkTargets()).not.toContain("/devices/pending");
  });
});

describe("Devices toolbar", () => {
  it("shows each tag filter from the URL as a chip and counts them on Filters", async () => {
    renderPage(["/?tags=prod&tags=edge"]);

    expect(
      await screen.findByRole("button", { name: "Remove the prod filter" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Remove the edge filter" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /filters 2/i }),
    ).toBeInTheDocument();
  });

  it("filters by a tag chosen in Filters", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.click(await screen.findByRole("button", { name: /^filters/i }));
    await user.click(await screen.findByRole("button", { name: "prod" }));

    await waitFor(() => {
      expect(requestedTags()).toEqual(["prod"]);
    });
    await user.keyboard("{Escape}");
    expect(
      screen.getByRole("button", { name: "Remove the prod filter" }),
    ).toBeInTheDocument();
  });

  it("opens Manage tags from the toolbar rather than from Filters", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.click(await screen.findByRole("button", { name: /^filters/i }));
    await screen.findByRole("button", { name: "prod" });
    expect(
      screen.queryByRole("button", { name: /manage tags/i }),
    ).not.toBeInTheDocument();
    await user.keyboard("{Escape}");

    await user.click(screen.getByRole("button", { name: "Manage tags" }));

    expect(
      await screen.findByRole("dialog", { name: "Manage tags" }),
    ).toBeInTheDocument();
  });

  it("drops a tag from the request when its chip is removed", async () => {
    const user = userEvent.setup();
    renderPage(["/?tags=prod&tags=edge"]);

    await user.click(
      await screen.findByRole("button", { name: "Remove the prod filter" }),
    );

    await waitFor(() => {
      expect(requestedTags()).toEqual(["edge"]);
    });
    expect(
      screen.queryByRole("button", { name: "Remove the prod filter" }),
    ).not.toBeInTheDocument();
  });

  it("drops every tag when Clear all is chosen", async () => {
    const user = userEvent.setup();
    renderPage(["/?tags=prod&tags=edge"]);

    await user.click(await screen.findByRole("button", { name: "Clear all" }));

    await waitFor(() => {
      expect(requestedTags()).toEqual([]);
    });
  });

  it("links Add Device to the install page", async () => {
    renderPage();

    expect(
      await screen.findByRole("link", { name: /add device/i }),
    ).toHaveAttribute("href", "/devices/add");
  });
});

describe("Devices search", () => {
  it("searches hostnames and tag values", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.type(
      await screen.findByPlaceholderText("Search by hostname or tag value..."),
      "ABC",
    );

    await waitFor(() => {
      expect(requestedFilter()).toContainEqual({
        type: "property",
        params: { name: "tags.value", operator: "contains", value: "ABC" },
      });
    });
  });
});

describe("Devices tag columns", () => {
  const serialDevices = () => [
    mockDevice({
      uid: "valued",
      name: "valued",
      tags: [mockTag({ name: "serial", value: "ABC123" })],
    }),
    mockDevice({
      uid: "labelled",
      name: "labelled",
      tags: [mockTag({ name: "serial" })],
    }),
    mockDevice({ uid: "untagged", name: "untagged", tags: [] }),
  ];

  function serveVocabulary(names: string[]) {
    server.use(
      http.get("*/api/tags", ({ request }) => {
        const filter = new URL(request.url).searchParams.get("filter");
        const nodes = filter ? (decodeB64url(filter) as FilterNode[]) : [];
        const lookup = nodes.find((node) => node.params.operator === "eq");
        const userTagsOnly = nodes.some(
          (node) =>
            node.params.name === "system" && node.params.value === false,
        );
        const userTagsAndLabels = nodes.some((node) => node.type === "group");
        const isLabel = (name: string) =>
          name.startsWith("device.shellhub.io/");
        const isSystem = (name: string) =>
          name.startsWith("shellhub.io/") || isLabel(name);
        const matching = names
          .filter((name) => !lookup || name === lookup.params.value)
          .filter((name) => !userTagsOnly || !isSystem(name))
          .filter(
            (name) => !userTagsAndLabels || !isSystem(name) || isLabel(name),
          );
        return jsonWithTotal(
          matching.map((name) => mockTag({ name, system: isSystem(name) })),
        );
      }),
    );
  }

  async function addColumn(
    name: string | RegExp,
    user = userEvent.setup(),
  ): Promise<ReturnType<typeof userEvent.setup>> {
    await user.click(await screen.findByRole("button", { name: /^columns/i }));
    await user.click(await screen.findByRole("checkbox", { name }));
    await user.keyboard("{Escape}");
    return user;
  }

  async function openColumnsMenu(user = userEvent.setup()) {
    await user.click(await screen.findByRole("button", { name: /^columns/i }));
    const menu = await screen.findByLabelText("Device list columns");
    await waitFor(() => {
      expect(menu).toContainElement(document.activeElement as HTMLElement);
    });
    return user;
  }

  function rowOf(name: string) {
    return screen.getByRole("row", { name: new RegExp(`\\b${name}\\b`) });
  }

  beforeEach(() => {
    serveVocabulary(["serial", "site", "rack", "env", "owner", "room"]);
  });

  it("shows a tag's value, a check for a plain tag, and a dash without the tag", async () => {
    setDevices(serialDevices());
    renderPage();
    await screen.findByText("valued");

    await addColumn("serial");

    expect(
      screen.getByRole("columnheader", { name: /serial/i }),
    ).toBeInTheDocument();
    expect(
      within(rowOf("valued")).getByRole("button", { name: "ABC123" }),
    ).toBeInTheDocument();
    expect(
      within(rowOf("labelled")).getByRole("img", { name: "Has serial" }),
    ).toBeInTheDocument();
    expect(within(rowOf("untagged")).getByText("—")).toBeInTheDocument();
  });

  it("keeps the column choice for this namespace only", async () => {
    setDevices(serialDevices());
    const { unmount } = renderPage();
    await screen.findByText("valued");
    await addColumn("serial");
    unmount();

    renderPage();
    expect(
      await screen.findByRole("columnheader", { name: /serial/i }),
    ).toBeInTheDocument();
    cleanupAndSwitchTenant();
    renderPage();
    await screen.findByText("valued");
    expect(
      screen.queryByRole("columnheader", { name: /serial/i }),
    ).not.toBeInTheDocument();
  });

  it("sorts by a tag column", async () => {
    setDevices(serialDevices());
    renderPage();
    await screen.findByText("valued");
    const user = await addColumn("serial");

    await user.click(screen.getByRole("button", { name: "Sort by serial" }));

    await waitFor(() => {
      expect(lastDevicesUrl?.searchParams.get("sort_by")).toBe("tag:serial");
    });
  });

  it("hides a tag column from its header", async () => {
    setDevices(serialDevices());
    renderPage();
    await screen.findByText("valued");
    const user = await addColumn("serial");

    await user.click(
      screen.getByRole("button", { name: "Hide the serial column" }),
    );

    expect(
      screen.queryByRole("columnheader", { name: /serial/i }),
    ).not.toBeInTheDocument();
  });

  it("drops a column naming a tag that no longer exists", async () => {
    setDevices(serialDevices());
    renderPage();
    await screen.findByText("valued");
    await addColumn("serial");
    serveVocabulary(["site"]);

    cleanupAndRender();

    await screen.findByText("valued");
    await waitFor(() => {
      expect(
        screen.queryByRole("columnheader", { name: /serial/i }),
      ).not.toBeInTheDocument();
    });
  });

  it("shows a column for a tag created after the tag list was read", async () => {
    setDevices(serialDevices());
    const queryClient = createTestQueryClient();
    queryClient.setDefaultOptions({
      queries: {
        ...queryClient.getDefaultOptions().queries,
        staleTime: 30_000,
      },
    });
    renderPage(["/"], queryClient);
    await screen.findByText("valued");
    serveVocabulary([
      "serial",
      "site",
      "rack",
      "env",
      "owner",
      "room",
      "fresh",
    ]);
    const user = await openColumnsMenu();
    await user.type(screen.getByLabelText("Search columns"), "fresh");

    await user.click(await screen.findByRole("checkbox", { name: "fresh" }));
    await user.keyboard("{Escape}");

    expect(
      await screen.findByRole("columnheader", { name: /fresh/i }),
    ).toBeInTheDocument();
  });

  it("frees the slot of a column whose tag was deleted elsewhere", async () => {
    setDevices(serialDevices());
    renderPage();
    await screen.findByText("valued");
    const user = userEvent.setup();
    for (const name of ["serial", "site", "rack", "env", "owner"]) {
      await addColumn(name, user);
    }
    serveVocabulary(["site", "rack", "env", "owner", "room"]);

    cleanupAndRender();
    await screen.findByText("valued");
    await waitFor(() => {
      expect(
        screen.queryByRole("columnheader", { name: /serial/i }),
      ).not.toBeInTheDocument();
    });
    await addColumn("room");

    expect(
      screen.getByRole("columnheader", { name: /room/i }),
    ).toBeInTheDocument();
  });

  it("drops a column naming a deleted tag when the namespace holds more tags than a page", async () => {
    setDevices(serialDevices());
    renderPage();
    await screen.findByText("valued");
    await addColumn("serial");
    server.use(
      http.get("*/api/tags", ({ request }) => {
        const filter = new URL(request.url).searchParams.get("filter");
        if (filter) return jsonWithTotal([], 0);
        const names = Array.from({ length: 100 }, (_, i) => `tag-${i}`);
        return jsonWithTotal(
          names.map((name) => mockTag({ name })),
          101,
        );
      }),
    );

    cleanupAndRender();

    await screen.findByText("valued");
    await waitFor(() => {
      expect(
        screen.queryByRole("columnheader", { name: /serial/i }),
      ).not.toBeInTheDocument();
    });
  });

  it("keeps a column whose tag is past the first page", async () => {
    setDevices(serialDevices());
    renderPage();
    await screen.findByText("valued");
    await addColumn("serial");
    server.use(
      http.get("*/api/tags", ({ request }) => {
        const filter = new URL(request.url).searchParams.get("filter");
        if (filter) return jsonWithTotal([mockTag({ name: "serial" })], 1);
        const names = Array.from({ length: 100 }, (_, i) => `tag-${i}`);
        return jsonWithTotal(
          names.map((name) => mockTag({ name })),
          101,
        );
      }),
    );

    cleanupAndRender();

    expect(
      await screen.findByRole("columnheader", { name: /serial/i }),
    ).toBeInTheDocument();
  });

  it("filters by a value clicked in a tag column, shown as a chip", async () => {
    setDevices(serialDevices());
    renderPage();
    await screen.findByText("valued");
    const user = await addColumn("serial");

    await user.click(
      within(rowOf("valued")).getByRole("button", { name: "ABC123" }),
    );

    await waitFor(() => {
      expect(requestedFilter()).toContainEqual({
        type: "property",
        params: { name: "tag:serial", operator: "eq", value: "ABC123" },
      });
    });
    expect(
      screen.getByRole("button", { name: "Remove the serial = ABC123 filter" }),
    ).toBeInTheDocument();
    expect(mockNavigate).not.toHaveBeenCalled();
  });

  it("treats a tag named like an object property as a plain tag", async () => {
    serveVocabulary(["constructor"]);
    setDevices([
      mockDevice({
        uid: "proto",
        name: "proto",
        tags: [mockTag({ name: "constructor" })],
      }),
    ]);
    renderPage();
    await screen.findByText("proto");

    await addColumn("constructor");

    expect(
      within(rowOf("proto")).getByRole("img", { name: "Has constructor" }),
    ).toBeInTheDocument();
  });

  it("finds a tag past the first hundred by searching the Columns menu", async () => {
    server.use(
      http.get("*/api/tags", ({ request }) => {
        const filter = new URL(request.url).searchParams.get("filter");
        const names =
          filter && JSON.stringify(decodeB64url(filter)).includes("rack")
            ? ["rack-101"]
            : Array.from({ length: 100 }, (_, i) => `tag-${i}`);
        return jsonWithTotal(
          names.map((name) => mockTag({ name })),
          101,
        );
      }),
    );
    setDevices(serialDevices());
    renderPage();
    await screen.findByText("valued");
    const user = await openColumnsMenu();

    await user.type(screen.getByLabelText("Search columns"), "rack");

    expect(
      await screen.findByRole("checkbox", { name: "rack-101" }),
    ).toBeInTheDocument();
  });

  it("keeps two value filters from a shared link and drops the rest", async () => {
    setDevices(serialDevices());
    renderPage(["/?values=serial%3DA&values=site%3DB&values=rack%3DC"]);
    await screen.findByText("valued");

    await waitFor(() => {
      expect(requestedValueTags()).toEqual(["tag:serial", "tag:site"]);
    });
  });

  it("says why a third value filter is not added", async () => {
    setDevices(serialDevices());
    renderPage(["/?values=site%3DB&values=rack%3DC"]);
    await screen.findByText("valued");
    const user = await addColumn("serial");

    await user.click(
      within(rowOf("valued")).getByRole("button", { name: "ABC123" }),
    );

    expect(screen.getByText("Up to 2 value filters")).toBeInTheDocument();
  });

  it("offers at most five tag columns", async () => {
    setDevices(serialDevices());
    renderPage();
    await screen.findByText("valued");
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /^columns/i }));

    for (const name of ["serial", "site", "rack", "env", "owner"]) {
      await user.click(await screen.findByRole("checkbox", { name }));
    }

    expect(screen.getByRole("checkbox", { name: "room" })).toBeDisabled();
  });

  function requestedValueTags(): string[] {
    return requestedFilter()
      .map((node) => node.params.name)
      .filter((name) => name.startsWith("tag:"));
  }

  it("follows a tag renamed in Manage Tags in the tag and value filters", async () => {
    setDevices(serialDevices());
    renderPage(["/?tags=serial&values=serial%3DA&values=site%3DB"]);
    await screen.findByText("valued");

    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: "Rename serial" }));

    await waitFor(() => {
      expect(requestedValueTags()).toEqual(["tag:serial-number", "tag:site"]);
    });
    expect(requestedTags()).toEqual(["serial-number"]);
  });

  it("drops a tag deleted in Manage Tags from the tag and value filters", async () => {
    setDevices(serialDevices());
    renderPage(["/?tags=serial&values=serial%3DA&values=site%3DB"]);
    await screen.findByText("valued");

    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: "Delete serial" }));

    await waitFor(() => {
      expect(requestedValueTags()).toEqual(["tag:site"]);
    });
    expect(requestedTags()).toEqual([]);
  });

  it("keeps the sort on a tag renamed while the list sorts by it", async () => {
    setDevices(serialDevices());
    renderPage();
    await screen.findByText("valued");
    const user = await addColumn("serial");
    await user.click(screen.getByRole("button", { name: "Sort by serial" }));
    await user.click(screen.getByRole("button", { name: "Sort by serial" }));
    await waitFor(() => {
      expect(lastDevicesUrl?.searchParams.get("order_by")).toBe("asc");
    });

    await user.click(screen.getByRole("button", { name: "Rename serial" }));

    await waitFor(() => {
      expect(lastDevicesUrl?.searchParams.get("sort_by")).toBe(
        "tag:serial-number",
      );
    });
    expect(lastDevicesUrl?.searchParams.get("order_by")).toBe("asc");
  });

  it("returns to the default sort when the sorted tag is deleted", async () => {
    setDevices(serialDevices());
    renderPage();
    await screen.findByText("valued");
    const user = await addColumn("serial");
    await user.click(screen.getByRole("button", { name: "Sort by serial" }));
    await waitFor(() => {
      expect(lastDevicesUrl?.searchParams.get("sort_by")).toBe("tag:serial");
    });

    await user.click(screen.getByRole("button", { name: "Delete serial" }));

    await waitFor(() => {
      expect(lastDevicesUrl?.searchParams.get("sort_by")).toBe("last_seen");
    });
  });

  it("hides a built-in column for this namespace only", async () => {
    setDevices(serialDevices());
    renderPage();
    await screen.findByText("valued");
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: /^columns/i }));
    await user.click(await screen.findByRole("checkbox", { name: "SSHID" }));
    await user.keyboard("{Escape}");

    expect(
      screen.queryByRole("columnheader", { name: "SSHID" }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: /last seen/i }),
    ).toBeInTheDocument();

    cleanupAndSwitchTenant();
    renderPage();
    expect(
      await screen.findByRole("columnheader", { name: "SSHID" }),
    ).toBeInTheDocument();
  });

  it("shows a system tag's value from the device and filters by it", async () => {
    serveVocabulary(["serial", "shellhub.io/os-version"]);
    setDevices([
      mockDevice({
        uid: "yocto",
        name: "yocto",
        info: {
          id: "poky",
          pretty_name: "Poky",
          arch: "aarch64",
          platform: "native",
          version: "v0.22.0",
          os_version: "5.0.1",
        },
      }),
      mockDevice({ uid: "old-agent", name: "old-agent" }),
    ]);
    renderPage();
    await screen.findByText("yocto");

    const user = await addColumn("OS version");

    expect(
      screen.getByRole("columnheader", { name: /^OS version/ }),
    ).toHaveAttribute("title", "shellhub.io/os-version");

    expect(within(rowOf("old-agent")).getByText("—")).toBeInTheDocument();
    await user.click(
      within(rowOf("yocto")).getByRole("button", { name: "5.0.1" }),
    );

    await waitFor(() => {
      expect(requestedFilter()).toContainEqual({
        type: "property",
        params: {
          name: "tag:shellhub.io/os-version",
          operator: "eq",
          value: "5.0.1",
        },
      });
    });
  });

  it("shows the owner's email in the owner column and filters by the owner's ID", async () => {
    serveVocabulary(["shellhub.io/owner"]);
    server.use(
      http.get("*/api/namespaces/:tenant/members", () =>
        jsonWithTotal([
          { id: "user-1", email: "ana@example.com", role: "operator" },
        ]),
      ),
    );
    setDevices([
      mockDevice({ uid: "owned", name: "owned", owner_id: "user-1" }),
    ]);
    renderPage();
    await screen.findByText("owned");

    const user = await addColumn("Owner");
    await user.click(
      await within(rowOf("owned")).findByRole("button", {
        name: "ana@example.com",
      }),
    );

    await waitFor(() => {
      expect(requestedFilter()).toContainEqual({
        type: "property",
        params: {
          name: "tag:shellhub.io/owner",
          operator: "eq",
          value: "user-1",
        },
      });
    });
    expect(
      await screen.findByTitle("shellhub.io/owner = user-1"),
    ).toHaveTextContent(/^Owner =\s*ana@example\.com$/);
    expect(
      screen.getByRole("button", {
        name: "Remove the Owner = ana@example.com filter",
      }),
    ).toBeInTheDocument();
  });

  it("shows each device's own OS pretty name and filters by the OS ID", async () => {
    setDevices([
      mockDevice({
        uid: "noble",
        name: "noble",
        info: {
          id: "ubuntu",
          pretty_name: "Ubuntu 24.04.1 LTS",
          arch: "amd64",
          platform: "native",
          version: "v0.22.0",
        },
      }),
      mockDevice({
        uid: "jammy",
        name: "jammy",
        info: {
          id: "ubuntu",
          pretty_name: "Ubuntu 22.04.5 LTS",
          arch: "amd64",
          platform: "native",
          version: "v0.22.0",
        },
      }),
    ]);
    renderPage();
    await screen.findByText("jammy");

    const user = await addColumn("OS");
    expect(
      within(rowOf("noble")).getByRole("button", {
        name: "Ubuntu 24.04.1 LTS",
      }),
    ).toBeInTheDocument();
    const jammyOS = within(rowOf("jammy")).getByRole("button", {
      name: "Ubuntu 22.04.5 LTS",
    });
    expect(jammyOS).toHaveAttribute("title", "Filter by OS = ubuntu");
    await user.click(jammyOS);

    await waitFor(() => {
      expect(requestedFilter()).toContainEqual({
        type: "property",
        params: { name: "tag:shellhub.io/os", operator: "eq", value: "ubuntu" },
      });
    });
    expect(
      await screen.findByTitle("shellhub.io/os = ubuntu"),
    ).toHaveTextContent(/^OS =\s*ubuntu$/);
  });

  it("searches every group of the Columns menu and asks for user tags only", async () => {
    let tagsFilter: FilterNode[] = [];
    server.use(
      http.get("*/api/tags", ({ request }) => {
        const filter = new URL(request.url).searchParams.get("filter");
        tagsFilter = filter ? (decodeB64url(filter) as FilterNode[]) : [];
        return jsonWithTotal([mockTag({ name: "archive" })]);
      }),
    );
    setDevices(serialDevices());
    renderPage();
    await screen.findByText("valued");

    const user = await openColumnsMenu();
    await user.type(screen.getByLabelText("Search columns"), "arch");

    expect(
      await screen.findByRole("checkbox", { name: "archive" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("checkbox", { name: "Architecture" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("checkbox", { name: "OS" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("list", { name: "Built-in columns" }),
    ).not.toBeInTheDocument();
    expect(tagsFilter).toEqual([
      { type: "operator", params: { name: "and" } },
      {
        type: "group",
        params: [
          {
            type: "property",
            params: { name: "system", operator: "bool", value: false },
          },
          { type: "operator", params: { name: "or" } },
          {
            type: "property",
            params: {
              name: "name",
              operator: "contains",
              value: "device.shellhub.io/",
            },
          },
        ],
      },
      {
        type: "property",
        params: { name: "name", operator: "contains", value: "arch" },
      },
    ]);
  });

  it("lists device facts apart from the user's tags in the Columns menu", async () => {
    serveVocabulary(["serial", "shellhub.io/arch", "device.shellhub.io/rack"]);
    setDevices(serialDevices());
    renderPage();
    await screen.findByText("valued");

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /^columns/i }));

    const facts = await screen.findByRole("list", {
      name: "Device fact columns",
    });
    expect(
      within(facts).getByRole("checkbox", { name: "Architecture" }),
    ).toBeInTheDocument();
    const tags = screen.getByRole("list", { name: "Tag columns" });
    expect(
      await within(tags).findByRole("checkbox", { name: "serial" }),
    ).toBeInTheDocument();
    expect(
      within(tags).getByRole("checkbox", { name: "device.shellhub.io/rack" }),
    ).toBeInTheDocument();
    expect(within(tags).queryByText(/^shellhub\.io/)).not.toBeInTheDocument();
  });

  describe("views", () => {
    function serveDefaultColumns(columns: string[]) {
      server.use(
        http.get("*/api/namespaces/:tenant", ({ params }) =>
          params.tenant === "provisioning-key"
            ? undefined
            : HttpResponse.json(
                mockNamespace({
                  settings: {
                    session_record: false,
                    connection_announcement: "",
                    legacy: false,
                    require_verified_device_key: false,
                    device_list_columns: columns,
                  },
                }),
              ),
        ),
      );
    }

    const header = (name: string | RegExp) =>
      screen.queryByRole("columnheader", { name });

    it("shows the namespace default columns until the user picks their own", async () => {
      serveDefaultColumns(["sshid", "tag:serial"]);
      setDevices(serialDevices());
      renderPage();

      expect(
        await screen.findByRole("columnheader", { name: /serial/i }),
      ).toBeInTheDocument();
      expect(header("SSHID")).toBeInTheDocument();
      expect(header(/last seen/i)).not.toBeInTheDocument();
    });

    it("keeps the other namespace default columns when the user hides one", async () => {
      serveDefaultColumns(["sshid", "last_seen", "tag:serial", "tag:site"]);
      setDevices(serialDevices());
      const { unmount } = renderPage();
      await screen.findByRole("columnheader", { name: /serial/i });

      const user = userEvent.setup();
      await user.click(
        screen.getByRole("button", { name: "Hide the serial column" }),
      );
      unmount();
      renderPage();

      expect(
        await screen.findByRole("columnheader", { name: /site/i }),
      ).toBeInTheDocument();
      expect(header(/serial/i)).not.toBeInTheDocument();
      expect(header("SSHID")).toBeInTheDocument();
    });

    it("goes back to the namespace default from the user's own columns", async () => {
      serveDefaultColumns(["tag:serial"]);
      setDevices(serialDevices());
      renderPage();
      await screen.findByRole("columnheader", { name: /serial/i });

      const user = userEvent.setup();
      await user.click(
        screen.getByRole("button", { name: "Hide the serial column" }),
      );
      await openColumnsMenu(user);
      expect(screen.getByText(/Your columns\./)).toBeInTheDocument();
      await user.click(
        screen.getByRole("button", { name: "Use the namespace default" }),
      );
      await user.keyboard("{Escape}");

      expect(
        await screen.findByRole("columnheader", { name: /serial/i }),
      ).toBeInTheDocument();
    });

    it("opens the columns a link carries over the user's own, and leaves the user's alone", async () => {
      setDevices(serialDevices());
      const first = renderPage();
      await screen.findByText("valued");
      await addColumn("rack");
      first.unmount();

      const shared = renderPage(["/?columns=last_seen,tag:serial"]);
      expect(
        await screen.findByRole("columnheader", { name: /serial/i }),
      ).toBeInTheDocument();
      expect(header(/rack/i)).not.toBeInTheDocument();
      expect(header("SSHID")).not.toBeInTheDocument();
      const user = userEvent.setup();
      await user.click(
        screen.getByRole("button", { name: "Hide the serial column" }),
      );
      await waitFor(() => {
        expect(header(/serial/i)).not.toBeInTheDocument();
      });
      shared.unmount();

      renderPage();
      expect(
        await screen.findByRole("columnheader", { name: /rack/i }),
      ).toBeInTheDocument();
      expect(header(/serial/i)).not.toBeInTheDocument();
    });

    it("ignores unknown keys and user tags past the limit in a link", async () => {
      setDevices(serialDevices());
      renderPage([
        "/?columns=bogus,tag:serial,tag:site,tag:rack,tag:env,tag:owner,tag:room,tag:,sshid",
      ]);

      expect(
        await screen.findByRole("columnheader", { name: /owner/i }),
      ).toBeInTheDocument();
      expect(header(/room/i)).not.toBeInTheDocument();
      expect(header("SSHID")).toBeInTheDocument();
      expect(header(/last seen/i)).not.toBeInTheDocument();
    });

    it("links an owner to the namespace default", async () => {
      seedAuthStore({ role: "owner" });
      setDevices(serialDevices());
      renderPage();
      await screen.findByText("valued");

      await openColumnsMenu();

      expect(
        screen.getByRole("button", { name: "Copy link to this view" }),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("link", { name: "Namespace default" }),
      ).toHaveAttribute("href", "/settings/general");
    });

    it("gives an operator no link to the namespace default", async () => {
      seedAuthStore({ role: "operator" });
      setDevices(serialDevices());
      renderPage();
      await screen.findByText("valued");

      await openColumnsMenu();

      expect(
        screen.getByRole("button", { name: "Copy link to this view" }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("link", { name: "Namespace default" }),
      ).not.toBeInTheDocument();
    });

    it("leaves a shared view for the user's own columns", async () => {
      setDevices(serialDevices());
      renderPage(["/?columns=tag:serial"]);
      await screen.findByRole("columnheader", { name: /serial/i });

      const user = await openColumnsMenu();
      expect(
        screen.getByText(/Columns from a shared link\./),
      ).toBeInTheDocument();
      await user.click(screen.getByRole("button", { name: "Use mine" }));
      await user.keyboard("{Escape}");

      await waitFor(() => {
        expect(header(/serial/i)).not.toBeInTheDocument();
      });
      expect(header("SSHID")).toBeInTheDocument();
    });
  });
});

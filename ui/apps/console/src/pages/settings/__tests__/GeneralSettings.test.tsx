import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { server, jsonWithTotal, setTags } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import { mockNamespace, mockTag } from "@/tests/factories";
import { seedAuthStore, VALID_JWT } from "@/tests/seedAuthStore";

vi.mock("@/components/common/CopyButton", async () => ({
  default: (await import("@/tests/mocks")).MockCopyButton,
}));

import { setEdition } from "@/tests/edition";
import GeneralSettings from "../GeneralSettings";

function defaultNs(settings: Partial<{ legacy: boolean }> = {}) {
  return mockNamespace({
    settings: {
      session_record: false,
      connection_announcement: "",
      legacy: false,
      require_verified_device_key: false,
      ...settings,
    },
  });
}

function renderGeneral() {
  return render(
    <MemoryRouter>
      <GeneralSettings />
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  setEdition("community");
  seedAuthStore();
  setTags(["serial", "site"]);
  server.use(
    http.get("*/api/namespaces/:tenant", () => HttpResponse.json(defaultNs())),
    http.get("*/api/access-policies", () => jsonWithTotal([])),
    http.put(
      "*/api/namespaces/:tenant",
      () => new HttpResponse(null, { status: 204 }),
    ),
    http.delete(
      "*/api/namespaces/:tenant",
      () => new HttpResponse(null, { status: 204 }),
    ),
    http.delete("*/api/namespaces/:tenant/members", () =>
      HttpResponse.json({}),
    ),
    http.get("*/api/auth/token/:tenant", () =>
      HttpResponse.json({ token: VALID_JWT }),
    ),
    http.get("*/api/stats", () =>
      HttpResponse.json({
        registered_devices: 3,
        online_devices: 2,
        active_sessions: 0,
        pending_devices: 0,
        rejected_devices: 0,
      }),
    ),
    http.get("*/api/devices", () => jsonWithTotal([])),
  );
});

describe("GeneralSettings", () => {
  it("shows the namespace name and tenant ID", async () => {
    renderGeneral();
    expect(await screen.findByText("my-namespace")).toBeInTheDocument();
    expect(
      within(screen.getByRole("group", { name: "Tenant ID" })).getByText(
        "tenant-456",
      ),
    ).toBeInTheDocument();
  });

  it("shows how many devices are online", async () => {
    renderGeneral();
    const online = await screen.findByRole("group", { name: "Online" });
    expect(await within(online).findByText("2")).toBeInTheDocument();
  });

  describe("as the owner", () => {
    it("names the role without repeating who owns it", async () => {
      renderGeneral();
      expect(await screen.findByText("owner")).toBeInTheDocument();
      expect(screen.queryByText(/owned by/i)).not.toBeInTheDocument();
    });

    it("offers to delete the namespace, not to leave it", async () => {
      renderGeneral();
      expect(
        await screen.findByRole("button", { name: "Delete namespace" }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: "Leave" }),
      ).not.toBeInTheDocument();
    });

    it("asks for the name before deleting", async () => {
      const user = userEvent.setup();
      renderGeneral();

      await user.click(
        await screen.findByRole("button", { name: "Delete namespace" }),
      );
      const dialog = screen.getByRole("dialog", { name: "Delete namespace" });
      const confirm = within(dialog).getByRole("button", {
        name: "Delete namespace",
      });
      expect(confirm).toBeDisabled();

      await user.type(
        within(dialog).getByLabelText(/type "my-namespace" to confirm/i),
        "my-namespace",
      );
      expect(confirm).toBeEnabled();
    });
  });

  describe("as a member who does not own it", () => {
    beforeEach(() => {
      seedAuthStore({ userId: "user-999", role: "operator" });
    });

    it("names the role and who owns the namespace", async () => {
      renderGeneral();
      expect(await screen.findByText("operator")).toBeInTheDocument();
      expect(screen.getByText(/owned by admin@test\.com/)).toBeInTheDocument();
    });

    it("offers to leave instead of delete", async () => {
      renderGeneral();
      expect(
        await screen.findByRole("button", { name: "Leave" }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: "Delete namespace" }),
      ).not.toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: "Rename" }),
      ).not.toBeInTheDocument();
    });

    it("confirms before leaving", async () => {
      const user = userEvent.setup();
      renderGeneral();

      await user.click(await screen.findByRole("button", { name: "Leave" }));

      expect(
        screen.getByRole("dialog", { name: "Leave namespace" }),
      ).toBeInTheDocument();
    });
  });

  describe("rename", () => {
    async function openRenameModal() {
      const user = userEvent.setup();
      renderGeneral();
      await user.click(await screen.findByRole("button", { name: "Rename" }));
      return user;
    }

    it("keeps Save disabled while the name is unchanged", async () => {
      await openRenameModal();
      expect(screen.getByRole("button", { name: /^save$/i })).toBeDisabled();
    });

    it("keeps Save disabled while the new name is invalid", async () => {
      const user = await openRenameModal();
      const input = screen.getByLabelText(/namespace name/i);
      await user.clear(input);
      await user.type(input, "ab");
      expect(screen.getByRole("button", { name: /^save$/i })).toBeDisabled();
    });

    it("enables Save once the name is changed and valid", async () => {
      const user = await openRenameModal();
      const input = screen.getByLabelText(/namespace name/i);
      await user.clear(input);
      await user.type(input, "new-valid-name");
      expect(screen.getByRole("button", { name: /^save$/i })).toBeEnabled();
    });

    it("closes after a successful rename", async () => {
      const user = await openRenameModal();
      const input = screen.getByLabelText(/namespace name/i);
      await user.clear(input);
      await user.type(input, "new-valid-name");
      await user.click(screen.getByRole("button", { name: /^save$/i }));
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });

    it("starts from the current name when reopened", async () => {
      const user = await openRenameModal();
      const input = screen.getByLabelText(/namespace name/i);
      await user.clear(input);
      await user.type(input, "changed-name");
      await user.click(screen.getByRole("button", { name: /cancel/i }));
      await user.click(screen.getByRole("button", { name: "Discard changes" }));
      await user.click(screen.getByRole("button", { name: "Rename" }));
      expect(screen.getByLabelText(/namespace name/i)).toHaveValue(
        "my-namespace",
      );
    });

    it("shows an error when the rename fails", async () => {
      server.use(
        http.put("*/api/namespaces/:tenant", () =>
          HttpResponse.json({}, { status: 500 }),
        ),
      );
      const user = await openRenameModal();
      const input = screen.getByLabelText(/namespace name/i);
      await user.clear(input);
      await user.type(input, "new-valid-name");
      await user.click(screen.getByRole("button", { name: /^save$/i }));
      expect(await screen.findByRole("alert")).toBeInTheDocument();
    });
  });
});

describe("GeneralSettings device list columns", () => {
  function serveColumns(columns: string[]) {
    server.use(
      http.get("*/api/namespaces/:tenant", () =>
        HttpResponse.json(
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

  function captureEdit() {
    const captured: { body?: unknown } = {};
    server.use(
      http.put("*/api/namespaces/:tenant", async ({ request }) => {
        captured.body = await request.json();
        return HttpResponse.json(defaultNs());
      }),
    );
    return captured;
  }

  it("saves the picked columns as the namespace default", async () => {
    const captured = captureEdit();
    const user = userEvent.setup();
    renderGeneral();
    const card = await screen.findByRole("group", {
      name: "Device list columns",
    });

    const save = within(card).getByRole("button", { name: "Save columns" });
    expect(save).toBeDisabled();
    await user.click(within(card).getByRole("checkbox", { name: "SSHID" }));
    await user.click(
      within(card).getByRole("checkbox", { name: "Architecture" }),
    );
    await user.click(within(card).getByPlaceholderText("Search tags..."));
    await user.click(await screen.findByRole("option", { name: "serial" }));
    await user.click(save);

    expect(await within(card).findByText("Saved")).toBeInTheDocument();
    expect(captured.body).toEqual({
      settings: {
        device_list_columns: [
          "os",
          "tags",
          "last_seen",
          "tag:serial",
          "tag:shellhub.io/arch",
        ],
      },
    });
  });

  it("offers the labels devices report as default tag columns", async () => {
    server.use(
      http.get("*/api/tags", ({ request }) => {
        const nodes = JSON.parse(
          atob(new URL(request.url).searchParams.get("filter") ?? ""),
        ) as { type: string; params: { name?: string; value?: unknown } }[];
        const readsLabels = nodes.some(
          (node) => node.params.value === "device.shellhub.io/",
        );
        const joinsWithAnd =
          nodes[0]?.type === "operator" && nodes[0].params.name === "and";
        if (readsLabels && !joinsWithAnd)
          return HttpResponse.json(
            { message: "stub: a label read must open with an and operator" },
            { status: 400 },
          );
        const names = readsLabels ? ["device.shellhub.io/rack"] : ["serial"];
        return jsonWithTotal(names.map((name) => mockTag({ name })));
      }),
    );
    const captured = captureEdit();
    const user = userEvent.setup();
    renderGeneral();
    const card = await screen.findByRole("group", {
      name: "Device list columns",
    });

    await user.click(within(card).getByPlaceholderText("Search tags..."));
    await user.click(
      await screen.findByRole("option", { name: "device.shellhub.io/rack" }),
    );
    await user.click(
      within(card).getByRole("button", { name: "Save columns" }),
    );

    expect(await within(card).findByText("Saved")).toBeInTheDocument();
    expect(captured.body).toEqual({
      settings: {
        device_list_columns: [
          "sshid",
          "os",
          "tags",
          "last_seen",
          "tag:device.shellhub.io/rack",
        ],
      },
    });
  });

  it("refuses to save a default with no columns", async () => {
    const user = userEvent.setup();
    renderGeneral();
    const card = await screen.findByRole("group", {
      name: "Device list columns",
    });

    for (const name of ["SSHID", "Operating System", "Tags", "Last Seen"]) {
      await user.click(within(card).getByRole("checkbox", { name }));
    }

    expect(
      within(card).getByRole("button", { name: "Save columns" }),
    ).toBeDisabled();
    expect(within(card).getByRole("alert")).toHaveTextContent(
      "Pick at least one column",
    );
  });

  it("resets the namespace default to the built-in columns", async () => {
    serveColumns(["sshid", "tag:serial"]);
    const captured = captureEdit();
    const user = userEvent.setup();
    renderGeneral();
    const card = await screen.findByRole("group", {
      name: "Device list columns",
    });

    expect(
      await within(card).findByRole("checkbox", { name: "Last Seen" }),
    ).not.toBeChecked();
    await user.click(
      within(card).getByRole("button", { name: "Reset to built-in columns" }),
    );

    await waitFor(() => {
      expect(captured.body).toEqual({ settings: { device_list_columns: [] } });
    });
  });

  it("shows the namespace default read-only to a member who may not edit it", async () => {
    serveColumns(["sshid", "tag:serial", "tag:shellhub.io/os"]);
    seedAuthStore({ role: "operator" });
    renderGeneral();
    const card = await screen.findByRole("group", {
      name: "Device list columns",
    });

    expect(
      await within(card).findByText("SSHID, serial, OS"),
    ).toBeInTheDocument();
    expect(within(card).queryByRole("checkbox")).not.toBeInTheDocument();
    expect(
      within(card).queryByRole("button", { name: "Save columns" }),
    ).not.toBeInTheDocument();
  });
});

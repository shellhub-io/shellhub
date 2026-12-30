import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import type { ContainerPolicy } from "@/client";
import {
  mockContainer,
  mockContainerPolicy,
  mockNamespace,
  mockTag,
} from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { server } from "@/tests/msw";
import { seedAuthStore, VALID_JWT } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import ContainerPolicies from "../index";

let sent: unknown;

function renderPage(policies: ContainerPolicy[]) {
  server.use(
    http.get("*/api/container-policies", () => HttpResponse.json(policies)),
  );
  render(<ContainerPolicies />, {
    wrapper: createTestWrapper({ initialEntries: ["/"] }),
  });
}

async function openNew() {
  const user = userEvent.setup();
  renderPage([]);
  await screen.findByText("No one can use containers yet");
  await user.click(screen.getByRole("button", { name: "Add Policy" }));
  await user.type(screen.getByLabelText("Name"), "Shop support");
  return user;
}

const save = () => screen.getByRole("button", { name: /create policy|save/i });

beforeEach(() => {
  sent = undefined;
  localStorage.clear();
  seedAuthStore();
  server.use(
    http.get("*/api/namespaces/api-key", () => HttpResponse.json([])),
    http.get("*/api/tags", () =>
      HttpResponse.json([mockTag({ name: "stores" })]),
    ),
    ...defaultHandlers,
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(mockNamespace()),
    ),
    http.get("*/api/auth/token/:tenant", () =>
      HttpResponse.json({ token: VALID_JWT, role: "owner" }),
    ),
    http.get("*/api/containers", () => HttpResponse.json([])),
    http.get("*/api/containers/hosts", () => HttpResponse.json([])),
    http.post("*/api/container-policies", async ({ request }) => {
      sent = await request.json();
      return HttpResponse.json(mockContainerPolicy());
    }),
    http.put("*/api/container-policies/:id", async ({ request }) => {
      sent = await request.json();
      return HttpResponse.json(mockContainerPolicy());
    }),
  );
});

describe("ContainerPolicies", () => {
  it("shows what a policy covers and lets someone do", async () => {
    renderPage([
      mockContainerPolicy({ name: "support" }),
      mockContainerPolicy({
        id: "2",
        name: "owner",
        labels: {},
        host_access: true,
      }),
      mockContainerPolicy({
        id: "3",
        name: "readers",
        operations: [],
      }),
    ]);

    const support = await screen.findByRole("row", { name: /support/ });
    expect(within(support).getByText("project=shop")).toBeInTheDocument();
    expect(within(support).queryByText("host access")).not.toBeInTheDocument();

    const owner = screen.getByRole("row", { name: /owner/ });
    expect(within(owner).getByText("All containers")).toBeInTheDocument();
    expect(within(owner).getByText("host access")).toBeInTheDocument();

    const readers = screen.getByRole("row", { name: /readers/ });
    expect(within(readers).getByText("view")).toBeInTheDocument();
    expect(within(readers).queryByText("exec")).not.toBeInTheDocument();
  });

  it("does not take a role nobody has yet for a mistake", async () => {
    renderPage([
      mockContainerPolicy({
        name: "Operators",
        subject: { type: "role", values: ["operator"] },
        subject_matches: false,
      }),
    ]);

    const row = await screen.findByRole("row", { name: /Operators/ });
    expect(
      within(row).getByTitle("Nobody has this role yet"),
    ).toHaveTextContent("operator");
  });

  it("creates a policy from labels and operations", async () => {
    const user = await openNew();
    const labels = screen.getByRole("combobox", { name: /containers/i });

    await user.type(labels, "com.docker.compose.project=shop{Enter}env=a=b");
    await user.click(screen.getByRole("button", { name: /^exec/i }));
    await user.click(save());

    await waitFor(() =>
      expect(sent).toEqual({
        name: "Shop support",
        subject: { type: "all-members", values: [] },
        filter: { all: true },
        source_ip: [],
        labels: { "com.docker.compose.project": "shop", env: "a=b" },
        operations: ["exec"],
        host_access: false,
      }),
    );
  });

  it("gives a policy to more than one role, and never to none", async () => {
    const user = await openNew();
    const role = (name: RegExp) => screen.getByRole("button", { name });

    await user.click(role(/^all members/i));
    await user.click(await screen.findByRole("button", { name: /^owner/i }));
    await user.click(role(/^administrator/i));
    await user.click(role(/^owner/i));
    await user.click(role(/^administrator/i));
    await user.click(role(/^operator/i));
    await user.click(screen.getByLabelText("Name"));
    await user.click(save());

    await waitFor(() =>
      expect(sent).toMatchObject({
        subject: { type: "role", values: ["administrator", "operator"] },
      }),
    );
  });

  it("keeps a policy to tagged hosts and to some addresses", async () => {
    const user = await openNew();

    await user.click(screen.getByRole("button", { name: "All hosts" }));
    await user.click(await screen.findByRole("button", { name: "Tags" }));
    await user.click(await screen.findByRole("button", { name: "stores" }));
    await user.click(screen.getByLabelText("Name"));
    await user.click(
      await screen.findByRole("button", { name: "More options" }),
    );
    await user.type(
      screen.getByPlaceholderText(/10\.0\.0\.5/),
      "10.0.0.0/8{Enter}",
    );
    await user.click(save());

    await waitFor(() =>
      expect(sent).toMatchObject({
        filter: { tags: ["stores"] },
        source_ip: ["10.0.0.0/8"],
      }),
    );
  });

  it("does not save while a label is half typed", async () => {
    const user = await openNew();

    await user.type(
      screen.getByRole("combobox", { name: /containers/i }),
      "shop",
    );
    expect(save()).toBeDisabled();

    await user.tab();
    expect(screen.getByText("Write a label as key=value")).toBeInTheDocument();
  });

  it("offers host access only with exec or manage, and says what it gives away", async () => {
    const user = await openNew();
    const hostAccess = { name: "Host access" };
    expect(screen.queryByRole("switch", hostAccess)).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /^manage/i }));
    expect(screen.getByRole("button", { name: /^operate/i })).toHaveAttribute(
      "aria-pressed",
      "true",
    );

    await user.click(screen.getByRole("switch", hostAccess));
    expect(screen.getByText(/amounts to root/i)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /^manage/i }));
    await user.click(save());

    await waitFor(() =>
      expect(sent).toMatchObject({ operations: [], host_access: false }),
    );
  });

  it("opens a policy as it was saved", async () => {
    const user = userEvent.setup();
    renderPage([mockContainerPolicy({ name: "support", host_access: true })]);

    await user.click(await screen.findByText("support"));
    const dialog = await screen.findByRole("dialog", {
      name: "Edit container policy",
    });
    expect(
      within(dialog).getByRole("button", {
        name: "Remove com.docker.compose.project=shop",
      }),
    ).toBeInTheDocument();

    await user.click(save());
    await waitFor(() =>
      expect(sent).toMatchObject({
        labels: { "com.docker.compose.project": "shop" },
        operations: ["exec"],
        host_access: true,
      }),
    );
  });

  describe("with devices that run containers", () => {
    beforeEach(() => {
      server.use(
        http.get("*/api/containers", () =>
          HttpResponse.json([
            mockContainer({
              id: "a",
              labels: {
                "com.docker.compose.project": "shop",
                "com.docker.compose.config-hash": "abc",
                tier: "front",
              },
            }),
            mockContainer({
              id: "b",
              name: "bank-web-1",
              project: "bank",
              labels: { "com.docker.compose.project": "bank", tier: "front" },
            }),
          ]),
        ),
      );
    });

    const covered = () =>
      within(screen.getByRole("list", { name: "Covered containers" }))
        .getAllByRole("listitem")
        .map((item) => item.textContent);

    it("shows what the labels cover, on every host", async () => {
      const user = await openNew();

      expect(await screen.findByRole("status")).toHaveTextContent(
        "Covers 2 containers now, of the 2 on 1 host",
      );

      await user.click(screen.getByRole("button", { name: "project bank" }));
      expect(covered()).toEqual(["bank-web-1 server-1"]);

      await user.click(screen.getByRole("button", { name: "project shop" }));
      expect(covered()).toEqual(["shop-web-1 server-1"]);

      await user.type(
        screen.getByRole("combobox", { name: /containers/i }),
        "tier=back{Enter}",
      );
      expect(screen.getByRole("status")).toHaveTextContent(
        "Covers 0 containers now",
      );

      await user.click(save());
      await waitFor(() =>
        expect(sent).toMatchObject({
          labels: { "com.docker.compose.project": "shop", tier: "back" },
        }),
      );
    });

    it("counts only the containers on the picked hosts", async () => {
      server.use(
        http.get("*/api/containers/hosts", () =>
          HttpResponse.json([{ device_uid: "elsewhere", tags: ["stores"] }]),
        ),
      );
      const user = await openNew();
      await user.click(screen.getByRole("button", { name: "All hosts" }));
      await user.click(await screen.findByRole("button", { name: "Tags" }));
      await user.click(await screen.findByRole("button", { name: "stores" }));

      expect(await screen.findByText(/of the 0 on 0 hosts/)).toBeVisible();
    });

    it("completes labels, without the ones Compose changes", async () => {
      await openNew();
      await screen.findByRole("button", { name: "project shop" });

      const input = screen.getByRole<HTMLInputElement>("combobox", {
        name: /containers/i,
      });
      expect([...(input.list?.options ?? [])].map((o) => o.value)).toEqual([
        "com.docker.compose.project=bank",
        "com.docker.compose.project=shop",
        "tier=front",
      ]);
    });

    it("says why there is no preview", async () => {
      server.use(
        http.get("*/api/containers", () =>
          HttpResponse.json({}, { status: 500 }),
        ),
      );
      await openNew();

      expect(
        await screen.findByText(/the containers could not be read/i),
      ).toBeInTheDocument();
    });
  });
});

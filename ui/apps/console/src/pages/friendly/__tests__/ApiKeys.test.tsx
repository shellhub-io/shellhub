import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import type { ApiKey } from "@/client";
import { mockApiKey, mockSshIdentity } from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import Team from "../Team";

let keys: ApiKey[] = [];

const deploy = mockApiKey({ name: "ci-deploy", type: "api", role: "operator" });

async function renderKeys() {
  render(<Team />, {
    wrapper: createTestWrapper({ initialEntries: ["/team"] }),
  });
  const user = userEvent.setup();
  await user.click(screen.getByRole("tab", { name: "API keys" }));
  return user;
}

beforeEach(() => {
  keys = [deploy];
  seedAuthStore({ role: "owner" });
  server.use(
    http.get("*/api/namespaces/:tenant/members", () => jsonWithTotal([])),
    http.get("*/api/namespaces/:tenant/invitations", () => jsonWithTotal([])),
    http.get("*/api/namespaces/api-key", ({ request }) => {
      const type = new URL(request.url).searchParams.get("type");
      return jsonWithTotal(keys.filter((key) => !type || key.type === type));
    }),
    http.get("*/api/namespaces/api-key/:name/ssh-identities", () =>
      HttpResponse.json([]),
    ),
    ...defaultHandlers,
  );
});

describe("friendly API keys", () => {
  it("says what a key can do and whether it reaches devices", async () => {
    server.use(
      http.get("*/api/namespaces/api-key/:name/ssh-identities", () =>
        HttpResponse.json([mockSshIdentity()]),
      ),
    );
    await renderKeys();

    const row = await screen.findByRole("row", { name: /ci-deploy/ });
    expect(row).toHaveTextContent(/Operator.*connects where allowed/);
    expect(row).toHaveTextContent("Never");
    expect(
      await within(row).findByRole("button", {
        name: "Manage device access of ci-deploy",
      }),
    ).toBeInTheDocument();
    expect(row).toHaveTextContent("1 SSH key");
  });

  it("offers to set up device access for a key without it", async () => {
    await renderKeys();

    expect(
      await screen.findByRole("button", {
        name: "Set up device access of ci-deploy",
      }),
    ).toBeInTheDocument();
    expect(screen.getByText("No access")).toBeInTheDocument();
  });

  it("marks only a key that expired", async () => {
    keys = [deploy, { ...deploy, name: "old", expires_in: 1_700_000_000 }];
    await renderKeys();

    const old = await screen.findByRole("row", { name: /old/ });
    expect(within(old).getByText("Expired")).toBeInTheDocument();
    expect(screen.getAllByText("Expired")).toHaveLength(1);
  });

  it("leaves AI agents to their own tab", async () => {
    keys = [deploy, { ...deploy, name: "claude", type: "mcp" }];
    await renderKeys();

    expect(await screen.findByText("ci-deploy")).toBeInTheDocument();
    expect(screen.queryByText("claude")).not.toBeInTheDocument();
  });

  it("creates a key and shows it once", async () => {
    let body: unknown;
    server.use(
      http.post("*/api/namespaces/api-key", async ({ request }) => {
        body = await request.json();
        return HttpResponse.json({ ...deploy, name: "backup", key: "s3cr3t" });
      }),
    );
    const user = await renderKeys();
    await user.click(screen.getByRole("button", { name: "New API key" }));
    const dialog = screen.getByRole("dialog");
    expect(
      within(dialog).getByRole("button", { name: "Create key" }),
    ).toBeDisabled();

    await user.click(within(dialog).getByRole("button", { name: "Observer" }));
    await user.click(within(dialog).getByRole("button", { name: "90 days" }));
    await user.type(within(dialog).getByLabelText("Name"), "backup{Enter}");

    expect(await within(dialog).findByText("s3cr3t")).toBeInTheDocument();
    expect(body).toEqual({ name: "backup", role: "observer", expires_at: 90 });
    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    expect(screen.queryByText("s3cr3t")).not.toBeInTheDocument();
  });

  it("says when the name is taken", async () => {
    server.use(
      http.post("*/api/namespaces/api-key", () =>
        HttpResponse.json(["name"], { status: 409 }),
      ),
    );
    const user = await renderKeys();
    await user.click(screen.getByRole("button", { name: "New API key" }));
    await user.type(screen.getByLabelText("Name"), "ci-deploy{Enter}");

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "already a key with this name",
    );
  });

  it("renames a key", async () => {
    let renamed: unknown;
    server.use(
      http.patch(
        "*/api/namespaces/api-key/:key",
        async ({ request, params }) => {
          renamed = { from: params.key, body: await request.json() };
          return new HttpResponse(null, { status: 200 });
        },
      ),
    );
    const user = await renderKeys();
    await user.click(
      await screen.findByRole("button", { name: "Edit ci-deploy" }),
    );
    await user.clear(screen.getByLabelText("Name"));
    await user.type(screen.getByLabelText("Name"), "deploy");
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(renamed).toEqual({
      from: "ci-deploy",
      body: { name: "deploy", role: "operator" },
    });
  });

  it("deletes a key after asking", async () => {
    server.use(
      http.delete("*/api/namespaces/api-key/:key", () => {
        keys = [];
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = await renderKeys();
    await user.click(
      await screen.findByRole("button", { name: "Delete ci-deploy" }),
    );
    await user.click(screen.getByRole("button", { name: "Delete" }));

    expect(await screen.findByText("No API keys yet")).toBeInTheDocument();
  });
});

import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AccessPolicy, ApiKey, SshIdentity } from "@/client";
import {
  mockAccessPolicy,
  mockApiKey,
  mockSshIdentity,
} from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import KeyAccessDialog from "../KeyAccessDialog";

const PUBLIC_KEY =
  "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl";

let identities: SshIdentity[] = [];
let policies: AccessPolicy[] = [];

function renderDialog(type: ApiKey["type"] = "api") {
  render(
    <KeyAccessDialog
      apiKey={mockApiKey({ id: "key", name: "ci-deploy", type })}
      onClose={vi.fn()}
    />,
    { wrapper: createTestWrapper({ initialEntries: ["/team"] }) },
  );
  return userEvent.setup();
}

beforeEach(() => {
  identities = [];
  policies = [];
  seedAuthStore({ role: "owner" });
  server.use(
    http.get("*/api/namespaces/api-key/:name/ssh-identities", () =>
      HttpResponse.json(identities),
    ),
    http.get("*/api/access-policies", () => jsonWithTotal(policies)),
    ...defaultHandlers,
  );
});

describe("KeyAccessDialog", () => {
  it("says where the key can go, by the policies that name it", async () => {
    policies = [
      mockAccessPolicy({
        id: "one",
        name: "CI to prod",
        subject: { type: "api-key", value: "key" },
        filter: { all: true, tags: [] },
        logins: ["deploy"],
      }),
      mockAccessPolicy({
        id: "two",
        name: "Someone else",
        subject: { type: "api-key", value: "other" },
      }),
    ];
    renderDialog();

    expect(
      await screen.findByRole("link", { name: "CI to prod" }),
    ).toHaveAttribute("href", "/access-policies/one");
    expect(screen.getByText("every device")).toBeInTheDocument();
    expect(screen.queryByText("Someone else")).not.toBeInTheDocument();
  });

  it("adds an SSH key that works only once, and shows it", async () => {
    let body: unknown;
    server.use(
      http.post(
        "*/api/namespaces/api-key/:name/ssh-identities",
        async ({ request }) => {
          body = await request.json();
          identities = [mockSshIdentity({ name: "runner" })];
          return HttpResponse.json(identities[0]);
        },
      ),
    );
    const user = renderDialog();
    await user.click(
      await screen.findByRole("button", { name: "Add SSH key" }),
    );
    expect(screen.getByRole("button", { name: "Add SSH key" })).toBeDisabled();

    await user.click(screen.getByRole("button", { name: "Text" }));
    await user.click(screen.getByLabelText("Public key"));
    await user.paste(PUBLIC_KEY);
    await user.type(screen.getByLabelText("Name"), "runner");
    await user.click(screen.getByRole("button", { name: "30 days" }));
    await user.click(screen.getByRole("checkbox", { name: /only once/ }));
    await user.click(screen.getByRole("button", { name: "Add SSH key" }));

    expect(await screen.findByText("runner")).toBeInTheDocument();
    expect(body).toEqual({
      name: "runner",
      data: PUBLIC_KEY,
      expires_in: 30,
      single_use: true,
    });
  });

  it("says when the SSH key is already in use", async () => {
    server.use(
      http.post("*/api/namespaces/api-key/:name/ssh-identities", () =>
        HttpResponse.json({}, { status: 409 }),
      ),
    );
    const user = renderDialog();
    await user.click(
      await screen.findByRole("button", { name: "Add SSH key" }),
    );
    await user.click(screen.getByRole("button", { name: "Text" }));
    await user.click(screen.getByLabelText("Public key"));
    await user.paste(PUBLIC_KEY);
    await user.type(screen.getByLabelText("Name"), "runner");
    await user.click(screen.getByRole("button", { name: "Add SSH key" }));

    expect(await screen.findByText(/already in use/)).toBeInTheDocument();
  });

  it("removes an SSH key after asking", async () => {
    identities = [mockSshIdentity({ name: "runner" })];
    server.use(
      http.delete("*/api/ssh-identities/:id", () => {
        identities = [];
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = renderDialog();
    await user.click(
      await screen.findByRole("button", { name: "Remove runner" }),
    );
    await user.click(screen.getByRole("button", { name: "Remove" }));

    expect(await screen.findByText(/None yet/)).toBeInTheDocument();
    await waitFor(() =>
      expect(screen.queryByText("runner")).not.toBeInTheDocument(),
    );
  });

  it("leaves an AI agent to ask for its own SSH key", async () => {
    renderDialog("mcp");

    expect(
      await screen.findByText(/gives you a link to allow its own/),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Add SSH key" }),
    ).not.toBeInTheDocument();
  });
});

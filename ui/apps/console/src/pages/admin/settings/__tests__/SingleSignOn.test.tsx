import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import SingleSignOn from "../SingleSignOn";

const created = vi.fn();
const updated = vi.fn();
const deleted = vi.fn();

function renderSection() {
  return render(
    <SingleSignOn
      saml={{ enabled: false }}
      publicUrl="https://shellhub.example.com"
      onSamlChanged={() => {}}
    />,
    {
      wrapper: createTestWrapper(),
    },
  );
}

beforeEach(() => {
  created.mockReset();
  updated.mockReset();
  deleted.mockReset();
  server.use(
    http.get("*/admin/api/sso/connectors", () =>
      HttpResponse.json([{ id: "acme", type: "oidc", name: "Acme Corp" }]),
    ),
    http.get("*/admin/api/sso/connectors/acme", () =>
      HttpResponse.json({
        id: "acme",
        type: "oidc",
        name: "Acme Corp",
        config: {
          issuer: "https://idp.acme.test/realms/acme",
          clientID: "shellhub",
          clientSecret: "s3cret",
          redirectURI: "http://localhost/api/dex/callback",
        },
      }),
    ),
    http.post("*/admin/api/sso/connectors", async ({ request }) => {
      created(await request.json());
      return new HttpResponse(null, { status: 201 });
    }),
    http.put("*/admin/api/sso/connectors/acme", async ({ request }) => {
      updated(await request.json());
      return new HttpResponse(null, { status: 200 });
    }),
    http.delete("*/admin/api/sso/connectors/acme", () => {
      deleted();
      return new HttpResponse(null, { status: 200 });
    }),
  );
});

describe("SingleSignOn", () => {
  it("keeps the settings the form does not show when editing", async () => {
    const user = userEvent.setup();
    server.use(
      http.get("*/admin/api/sso/connectors/acme", () =>
        HttpResponse.json({
          id: "acme",
          type: "oidc",
          name: "Acme Corp",
          config: {
            issuer: "https://idp.acme.test/realms/acme",
            clientID: "shellhub",
            clientSecret: "s3cret",
            redirectURI: "http://localhost/api/dex/callback",
            userIDKey: "oid",
            scopes: ["openid", "email"],
          },
        }),
      ),
    );
    renderSection();

    await user.click(
      await screen.findByRole("button", { name: "Edit Acme Corp" }),
    );
    await screen.findByDisplayValue("https://idp.acme.test/realms/acme");
    await user.click(screen.getByRole("button", { name: "Save Changes" }));

    await waitFor(() =>
      expect(updated).toHaveBeenCalledWith(
        expect.objectContaining({
          config: {
            issuer: "https://idp.acme.test/realms/acme",
            clientID: "shellhub",
            clientSecret: "s3cret",
            userIDKey: "oid",
            scopes: ["openid", "email"],
          },
        }),
      ),
    );
  });

  it("lists each provider with its type and ID", async () => {
    renderSection();

    expect(await screen.findByText("Acme Corp")).toBeInTheDocument();
    expect(screen.getByText("OpenID Connect")).toBeInTheDocument();
    expect(screen.getByText("acme")).toBeInTheDocument();
  });

  it("adds an OpenID Connect provider without sending a redirect URI", async () => {
    const user = userEvent.setup();
    renderSection();

    await user.click(
      await screen.findByRole("button", { name: /add provider/i }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "OpenID Connect" }),
    );
    await user.type(screen.getByLabelText("ID"), "corp");
    await user.type(screen.getByLabelText("Name"), "Corp SSO");
    await user.type(
      screen.getByLabelText("Issuer URL"),
      "https://sso.corp.test",
    );
    await user.type(screen.getByLabelText("Client ID"), "shellhub");
    await user.type(screen.getByLabelText("Client secret"), "secret");
    expect(
      screen.getByText("https://shellhub.example.com/api/dex/callback"),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Add Provider" }));

    await waitFor(() =>
      expect(created).toHaveBeenCalledWith({
        id: "corp",
        type: "oidc",
        name: "Corp SSO",
        config: {
          issuer: "https://sso.corp.test",
          clientID: "shellhub",
          clientSecret: "secret",
          scopes: ["openid", "profile", "email"],
        },
      }),
    );
  });

  it("asks an LDAP provider for its directory instead of a client", async () => {
    const user = userEvent.setup();
    renderSection();

    await user.click(
      await screen.findByRole("button", { name: /add provider/i }),
    );
    await user.click(await screen.findByRole("menuitem", { name: "LDAP" }));

    expect(screen.getByLabelText("Host")).toBeInTheDocument();
    expect(screen.queryByLabelText("Client ID")).not.toBeInTheDocument();
    expect(screen.queryByText(/callback url/i)).not.toBeInTheDocument();
  });

  it("edits a provider from its stored configuration, keeping its ID", async () => {
    const user = userEvent.setup();
    renderSection();

    await user.click(
      await screen.findByRole("button", { name: "Edit Acme Corp" }),
    );
    const name = await screen.findByLabelText("Name");
    expect(name).toHaveValue("Acme Corp");
    expect(screen.getByLabelText("ID")).toBeDisabled();

    await user.clear(name);
    await user.type(name, "Acme");
    await user.click(screen.getByRole("button", { name: "Save Changes" }));

    await waitFor(() =>
      expect(updated).toHaveBeenCalledWith(
        expect.objectContaining({
          name: "Acme",
          config: expect.objectContaining({
            issuer: "https://idp.acme.test/realms/acme",
          }) as unknown,
        }),
      ),
    );
  });

  it("says why the server refused a configuration", async () => {
    const user = userEvent.setup();
    server.use(
      http.put("*/admin/api/sso/connectors/acme", () =>
        HttpResponse.json({ message: "invalid" }, { status: 400 }),
      ),
    );
    renderSection();

    await user.click(
      await screen.findByRole("button", { name: "Edit Acme Corp" }),
    );
    await screen.findByLabelText("Name");
    await user.click(screen.getByRole("button", { name: "Save Changes" }));

    expect(
      await screen.findByText(/the provider refused this configuration/i),
    ).toBeInTheDocument();
  });

  it("removes a provider once confirmed", async () => {
    const user = userEvent.setup();
    renderSection();

    await user.click(
      await screen.findByRole("button", { name: "Remove Acme Corp" }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Remove" }));

    await waitFor(() => expect(deleted).toHaveBeenCalledOnce());
  });

  it.each(["OpenID Connect", "Microsoft"])(
    "shows the post-logout URIs to register for %s under the public URL",
    async (kind) => {
      const user = userEvent.setup();
      renderSection();

      await user.click(
        await screen.findByRole("button", { name: /add provider/i }),
      );
      await user.click(await screen.findByRole("menuitem", { name: kind }));

      expect(
        screen.getByText("https://shellhub.example.com/login?sso=signed_out"),
      ).toBeInTheDocument();
      expect(
        screen.getByText("https://shellhub.example.com/login?sso=switched"),
      ).toBeInTheDocument();
    },
  );

  it("shows no post-logout URIs for a provider ShellHub cannot sign out of", async () => {
    const user = userEvent.setup();
    renderSection();

    await user.click(
      await screen.findByRole("button", { name: /add provider/i }),
    );
    await user.click(await screen.findByRole("menuitem", { name: "GitHub" }));

    expect(
      screen.queryByText("https://shellhub.example.com/login?sso=signed_out"),
    ).not.toBeInTheDocument();
  });

  it("says why removing the last way to sign in is refused", async () => {
    const user = userEvent.setup();
    server.use(
      http.delete("*/admin/api/sso/connectors/acme", () =>
        HttpResponse.json({ message: "invalid" }, { status: 400 }),
      ),
    );
    renderSection();

    await user.click(
      await screen.findByRole("button", { name: "Remove Acme Corp" }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Remove" }));

    expect(
      await screen.findByText("You cannot turn off every way to sign in."),
    ).toBeInTheDocument();
  });

  it("refuses a GitHub provider that names no organization", async () => {
    const user = userEvent.setup();
    renderSection();

    await user.click(
      await screen.findByRole("button", { name: /add provider/i }),
    );
    await user.click(await screen.findByRole("menuitem", { name: "GitHub" }));
    await user.type(screen.getByLabelText("ID"), "github");
    await user.type(screen.getByLabelText("Name"), "GitHub");
    await user.type(screen.getByLabelText("Client ID"), "id");
    await user.type(screen.getByLabelText("Client secret"), "secret");
    const orgs = screen.getByLabelText("Allowed organizations");
    await user.type(orgs, "acme");
    await user.clear(orgs);

    expect(
      await screen.findByText(
        "List at least one organization, or any GitHub account could sign in",
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Add Provider" })).toBeDisabled();
  });

  it("sends the organizations a GitHub provider admits", async () => {
    const user = userEvent.setup();
    renderSection();

    await user.click(
      await screen.findByRole("button", { name: /add provider/i }),
    );
    await user.click(await screen.findByRole("menuitem", { name: "GitHub" }));
    await user.type(screen.getByLabelText("ID"), "github");
    await user.type(screen.getByLabelText("Name"), "GitHub");
    await user.type(
      screen.getByLabelText("Allowed organizations"),
      "acme, acme-labs",
    );
    await user.type(screen.getByLabelText("Client ID"), "id");
    await user.type(screen.getByLabelText("Client secret"), "secret");
    await user.click(screen.getByRole("button", { name: "Add Provider" }));

    await waitFor(() =>
      expect(created).toHaveBeenCalledWith({
        id: "github",
        type: "github",
        name: "GitHub",
        config: {
          clientID: "id",
          clientSecret: "secret",
          orgs: [{ name: "acme" }, { name: "acme-labs" }],
        },
      }),
    );
  });

  it("names the reason the server refused a configuration", async () => {
    const user = userEvent.setup();
    server.use(
      http.put("*/admin/api/sso/connectors/acme", () =>
        HttpResponse.json(
          {
            message: "invalid identity provider connector",
            fields: {
              config: "use the google type, which limits who signs in",
            },
          },
          { status: 400 },
        ),
      ),
    );
    renderSection();

    await user.click(
      await screen.findByRole("button", { name: "Edit Acme Corp" }),
    );
    await screen.findByLabelText("Name");
    await user.click(screen.getByRole("button", { name: "Save Changes" }));

    expect(
      await screen.findByText(
        /use the google type, which limits who signs in/i,
      ),
    ).toBeInTheDocument();
  });
});

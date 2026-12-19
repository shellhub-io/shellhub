import { describe, it, expect } from "vitest";
import {
  buildConnectorConfig,
  buildConnectorDefaults,
  type ConnectorFormValues,
} from "../connectorSchema";

function edited(
  type: ConnectorFormValues["type"],
  config: Record<string, unknown>,
  changes: Partial<ConnectorFormValues> = {},
) {
  const values = {
    ...buildConnectorDefaults({ id: "acme", type, name: "Acme", config }),
    ...changes,
  };
  return buildConnectorConfig(values, config);
}

describe("buildConnectorConfig", () => {
  it("gives a new OpenID Connect provider the usual scopes", () => {
    const values = {
      ...buildConnectorDefaults(null, "oidc"),
      issuer: "https://idp.example.com",
      clientID: "id",
      clientSecret: "secret",
    };

    expect(buildConnectorConfig(values)).toEqual({
      issuer: "https://idp.example.com",
      clientID: "id",
      clientSecret: "secret",
      scopes: ["openid", "profile", "email"],
    });
  });

  it("keeps a GitHub organization's teams while the organization stays listed", () => {
    const config = edited(
      "github",
      {
        clientID: "id",
        clientSecret: "secret",
        orgs: [
          { name: "acme", teams: ["ops"] },
          { name: "gone", teams: ["dev"] },
        ],
      },
      { orgs: "acme, new" },
    );

    expect(config.orgs).toEqual([
      { name: "acme", teams: ["ops"] },
      { name: "new" },
    ]);
  });

  it("keeps the LDAP search settings the form does not show", () => {
    const config = edited("ldap", {
      host: "ldap.example.com:636",
      startTLS: true,
      userSearch: {
        baseDN: "ou=people,dc=example,dc=com",
        username: "uid",
        idAttr: "uid",
        emailAttr: "mail",
        scope: "one",
      },
    });

    expect(config.startTLS).toBe(true);
    expect(config.userSearch).toEqual(
      expect.objectContaining({
        scope: "one",
        baseDN: "ou=people,dc=example,dc=com",
      }),
    );
  });

  it("drops a setting the form shows once it is cleared", () => {
    const config = edited(
      "gitlab",
      {
        clientID: "id",
        clientSecret: "secret",
        baseURL: "https://gitlab.example.com",
        groups: ["ops"],
      },
      { baseURL: "", groups: "" },
    );

    expect(config).not.toHaveProperty("baseURL");
    expect(config).not.toHaveProperty("groups");
  });

  it("never sends the redirect URI, which ShellHub sets", () => {
    const config = edited("microsoft", {
      clientID: "id",
      clientSecret: "secret",
      tenant: "contoso.onmicrosoft.com",
      redirectURI: "http://localhost/api/dex/callback",
      groups: ["admins"],
    });

    expect(config).not.toHaveProperty("redirectURI");
    expect(config.groups).toEqual(["admins"]);
  });
});

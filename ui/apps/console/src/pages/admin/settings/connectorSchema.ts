import { z } from "zod";

/**
 * The identity provider types an administrator may configure, in the order the form offers them.
 */
export const CONNECTOR_TYPES = [
  { value: "oidc", label: "OpenID Connect" },
  { value: "ldap", label: "LDAP" },
  { value: "github", label: "GitHub" },
  { value: "gitlab", label: "GitLab" },
  { value: "google", label: "Google" },
  { value: "microsoft", label: "Microsoft" },
] as const;

/**
 * One of [CONNECTOR_TYPES]' values.
 */
export type ConnectorType = (typeof CONNECTOR_TYPES)[number]["value"];

const OAUTH_TYPES: readonly ConnectorType[] = [
  "oidc",
  "github",
  "gitlab",
  "google",
  "microsoft",
];

/**
 * Whether a type sends the browser to the provider and back, so the provider needs ShellHub's
 * callback URL registered and the connector a client ID and secret.
 */
export function redirectsToProvider(type: ConnectorType): boolean {
  return OAUTH_TYPES.includes(type);
}

function isValidUrl(s: string): boolean {
  try {
    new URL(s);
    return true;
  } catch {
    return false;
  }
}

const bounded = (max: number) => z.string().max(max, `Up to ${max} characters`);

/**
 * Validates the connector form. Every type needs an id and a name; the rest depends on the type,
 * so only the fields of the chosen one are required.
 */
export const connectorSchema = z
  .object({
    type: z.enum(["oidc", "ldap", "github", "gitlab", "google", "microsoft"]),
    id: bounded(64),
    name: bounded(64),
    issuer: bounded(512),
    clientID: bounded(512),
    clientSecret: bounded(1024),
    baseURL: bounded(512),
    tenant: bounded(128),
    host: bounded(256),
    insecureNoSSL: z.boolean(),
    bindDN: bounded(512),
    bindPW: bounded(1024),
    baseDN: bounded(512),
    filter: bounded(512),
    usernameAttr: bounded(128),
    idAttr: bounded(128),
    emailAttr: bounded(128),
    nameAttr: bounded(128),
  })
  .superRefine((values, ctx) => {
    const required = (path: keyof typeof values, message: string) => {
      const value = values[path];
      if (typeof value === "string" && !value.trim()) {
        ctx.addIssue({ code: "custom", path: [path], message });
      }
    };

    if (!/^[a-z0-9][a-z0-9-]*$/.test(values.id)) {
      ctx.addIssue({
        code: "custom",
        path: ["id"],
        message:
          "Lowercase letters, digits and hyphens, starting with a letter or digit",
      });
    }
    required("name", "Name is required");

    if (redirectsToProvider(values.type)) {
      required("clientID", "Client ID is required");
      required("clientSecret", "Client secret is required");
    }

    if (values.type === "oidc") {
      if (!isValidUrl(values.issuer)) {
        ctx.addIssue({
          code: "custom",
          path: ["issuer"],
          message: "Must be a valid URL",
        });
      }
    }

    if (
      values.type === "gitlab" &&
      values.baseURL &&
      !isValidUrl(values.baseURL)
    ) {
      ctx.addIssue({
        code: "custom",
        path: ["baseURL"],
        message: "Must be a valid URL",
      });
    }

    if (values.type === "ldap") {
      required("host", "Host is required");
      required("baseDN", "Base DN is required");
      required("usernameAttr", "Username attribute is required");
      required("idAttr", "ID attribute is required");
      required("emailAttr", "Email attribute is required");
    }
  });

/**
 * The connector form's values, derived from the schema.
 */
export type ConnectorFormValues = z.infer<typeof connectorSchema>;

/**
 * A connector as the admin API returns it, configuration included.
 */
export interface StoredConnector {
  id: string;
  type: string;
  name: string;
  config?: Record<string, unknown>;
}

const text = (config: Record<string, unknown>, key: string): string => {
  const value = config[key];
  return typeof value === "string" ? value : "";
};

/**
 * The label CONNECTOR_TYPES gives a type, or the type itself for one the form does not offer.
 */
export function connectorTypeLabel(type: string): string {
  return CONNECTOR_TYPES.find((t) => t.value === type)?.label ?? type;
}

/**
 * Fills the form from a stored connector, or for a new one of newType with blanks and LDAP's usual
 * attribute names.
 */
export function buildConnectorDefaults(
  existing: StoredConnector | null | undefined,
  newType: ConnectorType = "oidc",
): ConnectorFormValues {
  const config = existing?.config ?? {};
  const search =
    typeof config.userSearch === "object" && config.userSearch !== null
      ? (config.userSearch as Record<string, unknown>)
      : {};
  const type = CONNECTOR_TYPES.some((t) => t.value === existing?.type)
    ? (existing?.type as ConnectorType)
    : newType;

  return {
    type,
    id: existing?.id ?? "",
    name: existing?.name ?? "",
    issuer: text(config, "issuer"),
    clientID: text(config, "clientID"),
    clientSecret: text(config, "clientSecret"),
    baseURL: text(config, "baseURL"),
    tenant: text(config, "tenant"),
    host: text(config, "host"),
    insecureNoSSL: config.insecureNoSSL === true,
    bindDN: text(config, "bindDN"),
    bindPW: text(config, "bindPW"),
    baseDN: text(search, "baseDN"),
    filter: text(search, "filter"),
    usernameAttr: text(search, "username") || "uid",
    idAttr: text(search, "idAttr") || "uid",
    emailAttr: text(search, "emailAttr") || "mail",
    nameAttr: text(search, "nameAttr") || "cn",
  };
}

const withOptional = (
  base: Record<string, unknown>,
  optional: Record<string, string>,
): Record<string, unknown> => {
  const config = { ...base };
  for (const [key, value] of Object.entries(optional)) {
    if (value.trim()) config[key] = value.trim();
  }
  return config;
};

/**
 * Builds the type-specific configuration the provider expects from the form. ShellHub sets the
 * redirect URI itself, so the form never sends one.
 */
export function buildConnectorConfig(
  values: ConnectorFormValues,
): Record<string, unknown> {
  switch (values.type) {
    case "oidc":
      return {
        issuer: values.issuer.trim(),
        clientID: values.clientID.trim(),
        clientSecret: values.clientSecret,
        scopes: ["openid", "profile", "email"],
      };
    case "gitlab":
      return withOptional(
        { clientID: values.clientID.trim(), clientSecret: values.clientSecret },
        { baseURL: values.baseURL },
      );
    case "microsoft":
      return withOptional(
        { clientID: values.clientID.trim(), clientSecret: values.clientSecret },
        { tenant: values.tenant },
      );
    case "github":
    case "google":
      return {
        clientID: values.clientID.trim(),
        clientSecret: values.clientSecret,
      };
    case "ldap":
      return withOptional(
        {
          host: values.host.trim(),
          insecureNoSSL: values.insecureNoSSL,
          ...(values.bindPW ? { bindPW: values.bindPW } : {}),
          userSearch: withOptional(
            {
              baseDN: values.baseDN.trim(),
              username: values.usernameAttr.trim(),
              idAttr: values.idAttr.trim(),
              emailAttr: values.emailAttr.trim(),
            },
            { filter: values.filter, nameAttr: values.nameAttr },
          ),
        },
        { bindDN: values.bindDN },
      );
  }
}

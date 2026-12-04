import { z } from "zod";
import type { AuthConnectorConfig } from "@/client";

/**
 * A connector type the API accepts, read from the generated client. A type the API adds fails to
 * compile here until the form gives it a label and says whether it redirects.
 */
export type ConnectorType = AuthConnectorConfig["type"];

const CONNECTOR_KINDS: Record<
  ConnectorType,
  { label: string; redirects: boolean }
> = {
  oidc: { label: "OpenID Connect", redirects: true },
  ldap: { label: "LDAP", redirects: false },
  github: { label: "GitHub", redirects: true },
  gitlab: { label: "GitLab", redirects: true },
  google: { label: "Google", redirects: true },
  microsoft: { label: "Microsoft", redirects: true },
};

const TYPE_VALUES = Object.keys(CONNECTOR_KINDS) as [
  ConnectorType,
  ...ConnectorType[],
];

/**
 * The identity provider types an administrator may configure, in the order the add menu offers
 * them.
 */
export const CONNECTOR_TYPES = TYPE_VALUES.map((value) => ({
  value,
  label: CONNECTOR_KINDS[value].label,
}));

/**
 * Whether a type sends the browser to the provider and back, so the provider needs ShellHub's
 * callback URL registered and the connector a client ID and secret.
 */
export function redirectsToProvider(type: ConnectorType): boolean {
  return CONNECTOR_KINDS[type].redirects;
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

const MAX_LISTED = 32;

function splitList(value: string): string[] {
  return value.split(/[\s,]+/).filter(Boolean);
}

function onGitLabDotCom(baseURL: string): boolean {
  if (!baseURL.trim()) return true;
  try {
    return new URL(baseURL).hostname.toLowerCase() === "gitlab.com";
  } catch {
    return false;
  }
}

const OPEN_MICROSOFT_TENANTS = ["common", "organizations", "consumers"];

/**
 * Validates the connector form. Every type needs an id and a name; the rest depends on the type,
 * so only the fields of the chosen one are required.
 */
export const connectorSchema = z
  .object({
    type: z.enum(TYPE_VALUES),
    id: bounded(64),
    name: bounded(64),
    issuer: bounded(512),
    clientID: bounded(512),
    clientSecret: bounded(1024),
    baseURL: bounded(512),
    tenant: bounded(128),
    hostedDomains: bounded(2048),
    orgs: bounded(2048),
    groups: bounded(2048),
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

    const restricted = (
      path: "hostedDomains" | "orgs" | "groups",
      message: string,
    ) => {
      const listed = splitList(values[path]);
      if (listed.length === 0) {
        ctx.addIssue({ code: "custom", path: [path], message });
      } else if (listed.length > MAX_LISTED) {
        ctx.addIssue({
          code: "custom",
          path: [path],
          message: `Up to ${MAX_LISTED} entries`,
        });
      }
    };

    if (values.type === "google") {
      restricted(
        "hostedDomains",
        "List at least one domain, or any Google account could sign in",
      );
    }
    if (values.type === "github") {
      restricted(
        "orgs",
        "List at least one organization, or any GitHub account could sign in",
      );
    }
    if (values.type === "gitlab" && onGitLabDotCom(values.baseURL)) {
      restricted(
        "groups",
        "List at least one group, or any gitlab.com account could sign in",
      );
    }
    if (
      values.type === "microsoft" &&
      (!values.tenant.trim() ||
        OPEN_MICROSOFT_TENANTS.includes(values.tenant.trim().toLowerCase()))
    ) {
      ctx.addIssue({
        code: "custom",
        path: ["tenant"],
        message:
          "Set your directory's tenant, or any Microsoft account could sign in",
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
 * The connector form's values. Every type's fields are present, blank unless the chosen type uses
 * them, and buildConnectorConfig sends only the chosen type's.
 */
export type ConnectorFormValues = z.infer<typeof connectorSchema>;

const text = (config: Record<string, unknown>, key: string): string => {
  const value = config[key];
  return typeof value === "string" ? value : "";
};

const joined = (values: unknown[]): string =>
  values.filter((v): v is string => typeof v === "string").join(", ");

const list = (config: Record<string, unknown>, key: string): unknown[] => {
  const value = config[key];
  return Array.isArray(value) ? value : [];
};

/**
 * The label CONNECTOR_TYPES gives a type, or the type itself for one the form does not offer.
 */
export function connectorTypeLabel(type: string): string {
  return Object.hasOwn(CONNECTOR_KINDS, type)
    ? CONNECTOR_KINDS[type as ConnectorType].label
    : type;
}

/**
 * Fills the form from a stored connector, or for a new one of newType with blanks and LDAP's usual
 * attribute names.
 */
export function buildConnectorDefaults(
  existing: AuthConnectorConfig | null | undefined,
  newType: ConnectorType = "oidc",
): ConnectorFormValues {
  const config = existing?.config ?? {};
  const search =
    typeof config.userSearch === "object" && config.userSearch !== null
      ? (config.userSearch as Record<string, unknown>)
      : {};
  const type = existing?.type ?? newType;

  return {
    type,
    id: existing?.id ?? "",
    name: existing?.name ?? "",
    issuer: text(config, "issuer"),
    clientID: text(config, "clientID"),
    clientSecret: text(config, "clientSecret"),
    baseURL: text(config, "baseURL"),
    tenant: text(config, "tenant"),
    hostedDomains: joined(list(config, "hostedDomains")),
    orgs: joined(
      list(config, "orgs").map((org) =>
        typeof org === "object" && org !== null
          ? (org as Record<string, unknown>).name
          : undefined,
      ),
    ),
    groups: joined(list(config, "groups")),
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
    case "gitlab": {
      const groups = splitList(values.groups);
      return withOptional(
        {
          clientID: values.clientID.trim(),
          clientSecret: values.clientSecret,
          ...(groups.length > 0 ? { groups } : {}),
        },
        { baseURL: values.baseURL },
      );
    }
    case "microsoft":
      return {
        clientID: values.clientID.trim(),
        clientSecret: values.clientSecret,
        tenant: values.tenant.trim(),
      };
    case "github":
      return {
        clientID: values.clientID.trim(),
        clientSecret: values.clientSecret,
        orgs: splitList(values.orgs).map((name) => ({ name })),
      };
    case "google":
      return {
        clientID: values.clientID.trim(),
        clientSecret: values.clientSecret,
        hostedDomains: splitList(values.hostedDomains),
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

import { z } from "zod";
import type { AuthConnectorConfig, AuthConnectorType } from "@/client";
import { isWebUrl } from "@/utils/webUrl";

/**
 * A connector type the API accepts, read from the generated client. A type the API adds fails to
 * compile here until the form gives it a label, says whether it redirects and signs out, names the
 * settings its form owns, and says how to check its fields and build its configuration.
 */
export type ConnectorType = AuthConnectorType;

const bounded = (max: number) => z.string().max(max, `Up to ${max} characters`);

const MAX_LISTED = 32;

function splitList(value: string): string[] {
  return value.split(/[\s,]+/).filter(Boolean);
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

const formShape = z.object({
  type: z.string(),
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
});

type FormFields = Omit<z.infer<typeof formShape>, "type">;
type TextField = {
  [K in keyof FormFields]: FormFields[K] extends string ? K : never;
}[keyof FormFields];

interface FieldChecks {
  required: (path: TextField, message: string) => void;
  url: (path: TextField) => void;
  listed: (path: "hostedDomains" | "orgs" | "groups", message: string) => void;
}

type Config = Record<string, unknown>;

interface ConnectorKind {
  label: string;
  redirects: boolean;
  signsOut: boolean;
  check: (values: FormFields, checks: FieldChecks) => void;
  owns: readonly string[];
  defaults?: Config;
  toConfig: (values: FormFields, existing: Config) => Config;
}

const LDAP_SEARCH_FIELDS = [
  "baseDN",
  "username",
  "idAttr",
  "emailAttr",
  "filter",
  "nameAttr",
] as const;

const record = (value: unknown): Config =>
  typeof value === "object" && value !== null && !Array.isArray(value)
    ? (value as Config)
    : {};

const without = (config: Config, keys: readonly string[]): Config =>
  Object.fromEntries(
    Object.entries(config).filter(([key]) => !keys.includes(key)),
  );

const clientCredentials = (values: FormFields) => ({
  clientID: values.clientID.trim(),
  clientSecret: values.clientSecret,
});

const CONNECTOR_KINDS: Record<ConnectorType, ConnectorKind> = {
  oidc: {
    label: "OpenID Connect",
    redirects: true,
    signsOut: true,
    check: (_, { url }) => url("issuer"),
    owns: ["issuer", "clientID", "clientSecret"],
    defaults: { scopes: ["openid", "profile", "email"] },
    toConfig: (values) => ({
      issuer: values.issuer.trim(),
      ...clientCredentials(values),
    }),
  },
  ldap: {
    label: "LDAP",
    redirects: false,
    signsOut: false,
    check: (_, { required }) => {
      required("host", "Host is required");
      required("baseDN", "Base DN is required");
      required("usernameAttr", "Username attribute is required");
      required("idAttr", "ID attribute is required");
      required("emailAttr", "Email attribute is required");
    },
    owns: ["host", "insecureNoSSL", "bindPW", "bindDN"],
    toConfig: (values, existing) =>
      withOptional(
        {
          host: values.host.trim(),
          insecureNoSSL: values.insecureNoSSL,
          ...(values.bindPW ? { bindPW: values.bindPW } : {}),
          userSearch: withOptional(
            {
              ...without(record(existing.userSearch), LDAP_SEARCH_FIELDS),
              baseDN: values.baseDN.trim(),
              username: values.usernameAttr.trim(),
              idAttr: values.idAttr.trim(),
              emailAttr: values.emailAttr.trim(),
            },
            { filter: values.filter, nameAttr: values.nameAttr },
          ),
        },
        { bindDN: values.bindDN },
      ),
  },
  github: {
    label: "GitHub",
    redirects: true,
    signsOut: false,
    check: (_, { listed }) =>
      listed(
        "orgs",
        "List at least one organization, or any GitHub account could sign in",
      ),
    owns: ["clientID", "clientSecret", "orgs"],
    toConfig: (values, existing) => {
      const stored = new Map(
        list(existing, "orgs")
          .map(record)
          .map((org) => [org.name, org] as const),
      );
      return {
        ...clientCredentials(values),
        orgs: splitList(values.orgs).map((name) => ({
          ...stored.get(name),
          name,
        })),
      };
    },
  },
  gitlab: {
    label: "GitLab",
    redirects: true,
    signsOut: false,
    check: (values, { url }) => {
      if (values.baseURL) url("baseURL");
    },
    owns: ["clientID", "clientSecret", "groups", "baseURL"],
    toConfig: (values) => {
      const groups = splitList(values.groups);
      return withOptional(
        {
          ...clientCredentials(values),
          ...(groups.length > 0 ? { groups } : {}),
        },
        { baseURL: values.baseURL },
      );
    },
  },
  google: {
    label: "Google",
    redirects: true,
    signsOut: false,
    check: (_, { listed }) =>
      listed(
        "hostedDomains",
        "List at least one domain, or any Google account could sign in",
      ),
    owns: ["clientID", "clientSecret", "hostedDomains"],
    toConfig: (values) => ({
      ...clientCredentials(values),
      hostedDomains: splitList(values.hostedDomains),
    }),
  },
  microsoft: {
    label: "Microsoft",
    redirects: true,
    signsOut: true,
    check: (_, { required }) =>
      required(
        "tenant",
        "Set your directory's tenant, or any Microsoft account could sign in",
      ),
    owns: ["clientID", "clientSecret", "tenant"],
    toConfig: (values) => ({
      ...clientCredentials(values),
      tenant: values.tenant.trim(),
    }),
  },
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

/**
 * Whether ShellHub can sign the browser out of a type's provider too, so the provider needs
 * ShellHub's post-logout URLs registered.
 */
export function signsOutOfProvider(type: ConnectorType): boolean {
  return CONNECTOR_KINDS[type].signsOut;
}

/**
 * Validates the connector form. Every type needs an id and a name; the rest depends on the type,
 * so only the fields of the chosen one are required. Whether a configuration admits any account of
 * a public provider, such as a gitlab.com provider without groups or Microsoft's common tenant, is
 * the server's to decide: it refuses one with a reason the form shows.
 */
export const connectorSchema = formShape
  .extend({ type: z.enum(TYPE_VALUES) })
  .superRefine((values, ctx) => {
    const issue = (path: string, message: string) =>
      ctx.addIssue({ code: "custom", path: [path], message });

    const checks: FieldChecks = {
      required: (path, message) => {
        if (!values[path].trim()) issue(path, message);
      },
      url: (path) => {
        if (!isWebUrl(values[path])) issue(path, "Must be a valid URL");
      },
      listed: (path, message) => {
        const listed = splitList(values[path]);
        if (listed.length === 0) issue(path, message);
        else if (listed.length > MAX_LISTED)
          issue(path, `Up to ${MAX_LISTED} entries`);
      },
    };

    if (!/^[a-z0-9][a-z0-9-]*$/.test(values.id)) {
      issue(
        "id",
        "Lowercase letters, digits and hyphens, starting with a letter or digit",
      );
    }
    checks.required("name", "Name is required");

    if (redirectsToProvider(values.type)) {
      checks.required("clientID", "Client ID is required");
      checks.required("clientSecret", "Client secret is required");
    }

    CONNECTOR_KINDS[values.type].check(values, checks);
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
  const search = record(config.userSearch);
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
    orgs: joined(list(config, "orgs").map((org) => record(org).name)),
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

/**
 * Builds the type-specific configuration the provider expects from the form. ShellHub sets the
 * redirect URI itself, so the form never sends one. Editing starts from the stored configuration,
 * existing, and replaces only the settings the form shows, so one set through the API, such as a
 * GitHub organization's teams or an OIDC userIDKey, survives the edit.
 */
export function buildConnectorConfig(
  values: ConnectorFormValues,
  existing: Record<string, unknown> = {},
): Record<string, unknown> {
  const kind = CONNECTOR_KINDS[values.type];

  return {
    ...kind.defaults,
    ...without(existing, [...kind.owns, "redirectURI"]),
    ...kind.toConfig(values, existing),
  };
}

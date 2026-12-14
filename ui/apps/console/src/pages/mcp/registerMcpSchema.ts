import { z } from "zod";
import { validateKeyName } from "@/utils/validation";
import { addTagFilterIssues } from "@/utils/deviceFilter";
import type { AccessPolicyRequest, ApiKeyCreate } from "@/client";
import { connectionRole } from "./connectionAbilities";

const MAX_POLICY_LOGINS = 32;
const MAX_LOGIN_LENGTH = 32;

function parseLogins(value: string): string[] {
  return value
    .split(",")
    .map((login) => login.trim())
    .filter(Boolean);
}

/**
 * Validates the register-connection form. A connection that runs commands needs one to 32 logins
 * of up to 32 characters each, and one reaching tagged devices needs the tags addTagFilterIssues
 * accepts.
 */
export const registerMcpSchema = z
  .object({
    name: z.string().superRefine((value, ctx) => {
      const nameError = validateKeyName(value.trim());
      if (nameError) ctx.addIssue({ code: "custom", message: nameError });
    }),
    run: z.boolean(),
    manage: z.boolean(),
    reach: z.enum(["all", "tags"]),
    tags: z.array(z.string()),
    logins: z.string(),
    expiresIn: z.string(),
  })
  .superRefine((values, ctx) => {
    if (!values.run) return;
    const logins = parseLogins(values.logins);
    if (logins.length === 0) {
      ctx.addIssue({
        code: "custom",
        path: ["logins"],
        message: "Name at least one login.",
      });
    } else if (
      logins.length > MAX_POLICY_LOGINS ||
      logins.some((login) => login.length > MAX_LOGIN_LENGTH)
    ) {
      ctx.addIssue({
        code: "custom",
        path: ["logins"],
        message: `Name up to ${MAX_POLICY_LOGINS} logins of up to ${MAX_LOGIN_LENGTH} characters each.`,
      });
    }
    if (values.reach === "tags") addTagFilterIssues(values.tags, ctx);
  });

/**
 * The register-connection form's values. Once the schema passes, a form with `run` names one to 32
 * logins of up to 32 characters each, and one reaching tagged devices names the tags
 * addTagFilterIssues accepts.
 */
export type RegisterMcpFormValues = z.infer<typeof registerMcpSchema>;

/**
 * What the register-connection form starts as: a read-only connection expiring in a year.
 */
export const REGISTER_MCP_DEFAULTS: RegisterMcpFormValues = {
  name: "",
  run: false,
  manage: false,
  reach: "all",
  tags: [],
  logins: "",
  expiresIn: "365",
};

/**
 * Builds the create request for the connection's MCP-typed API key, with the role its abilities
 * need.
 */
export function buildRegisterMcpKeyBody(
  values: RegisterMcpFormValues,
): ApiKeyCreate {
  return {
    name: values.name.trim(),
    role: connectionRole(values.manage),
    expires_at: Number(values.expiresIn) as ApiKeyCreate["expires_at"],
    type: "mcp",
  };
}

/**
 * Builds the allow policy that lets the key keyID open sessions where the form says, or null for a
 * connection that does not run commands.
 */
export function buildRegisterMcpPolicyBody(
  values: RegisterMcpFormValues,
  keyID: string,
): AccessPolicyRequest | null {
  if (!values.run) return null;

  return {
    name: `${values.name.trim()}-access`,
    subject: { type: "api-key", value: keyID },
    filter: values.reach === "all" ? { all: true } : { tags: values.tags },
    logins: parseLogins(values.logins),
    action: "allow",
  };
}

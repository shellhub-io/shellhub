import { z } from "zod";
import { validateKeyName } from "@/utils/validation";
import type { AccessPolicyRequest, ApiKeyCreate } from "@/client";
import { connectionRole } from "./connectionAbilities";

function parseLogins(value: string): string[] {
  return value
    .split(",")
    .map((login) => login.trim())
    .filter(Boolean);
}

/**
 * Validates the register-connection form. A connection that runs commands needs at least one login,
 * and one reaching tagged devices needs at least one tag, or its policy would reach nothing.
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
    if (parseLogins(values.logins).length === 0) {
      ctx.addIssue({
        code: "custom",
        path: ["logins"],
        message: "Name at least one login.",
      });
    }
    if (values.reach === "tags" && values.tags.length === 0) {
      ctx.addIssue({
        code: "custom",
        path: ["tags"],
        message: "Pick at least one tag.",
      });
    }
  });

/**
 * The register-connection form's values, derived from the schema.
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
    role: connectionRole(values.run, values.manage),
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

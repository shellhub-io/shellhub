/**
 * Who keeps an account's details besides its owner: a SAML IdP keeps both emails, and an identity
 * provider that created the account keeps its name and email and leaves it no password.
 */
export type ProfileManagedBy = "saml" | "provider";

/**
 * Who keeps the details of an account of origin besides its owner, undefined for an account
 * nobody else manages.
 */
export function profileManagedBy(
  origin: string | null,
): ProfileManagedBy | undefined {
  if (origin === "saml") return "saml";
  if (origin === "external") return "provider";
  return undefined;
}

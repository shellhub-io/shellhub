import type { AccessPolicy } from "@/client";

/**
 * What the names behind a policy's subject are read from. Each answers undefined for an id it does
 * not know, and the sentence then shows the start of the id.
 */
export interface SubjectNames {
  memberEmail: (id: string) => string | undefined;
  apiKeyName: (id: string) => string | undefined;
}

/**
 * An access policy as the parts of a sentence: who, whether they can, where and as whom.
 */
export interface PolicyWords {
  who: string;
  can: string;
  where: string;
  as: string;
}

/**
 * What a policy says, whether it is stored or still being written.
 */
export type PolicyDraft = Pick<
  AccessPolicy,
  | "subject"
  | "logins"
  | "source_ip"
  | "action"
  | "require_reauth"
  | "reauth_period"
> & { filter: { all: boolean; tags: { name: string }[] } };

/**
 * What a list says of a policy whose subject no one able to connect matches.
 */
export const NO_EFFECT = "No effect: matches nobody";

const anyOf = new Intl.ListFormat("en", { type: "disjunction" });
const MINUTE = 60;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

function subjectWords(
  { type, value }: AccessPolicy["subject"],
  { memberEmail, apiKeyName }: SubjectNames,
  denied: boolean,
): Pick<PolicyWords, "who" | "can"> {
  const can = denied ? "cannot log in to" : "can log in to";
  switch (type) {
    case "all-members":
      return {
        who: `${denied ? "Nobody" : "Everyone"} in the namespace`,
        can: "can log in to",
      };
    case "role":
      return {
        who: `${denied ? "Nobody" : "Anyone"} with the ${value} role`,
        can: "can log in to",
      };
    case "api-key":
      return {
        who: `The API key ${apiKeyName(value) ?? `${value.slice(0, 12)}…`}`,
        can,
      };
    default:
      return { who: memberEmail(value) ?? `${value.slice(0, 12)}…`, can };
  }
}

function deviceWords(
  { all, tags }: PolicyDraft["filter"],
  denied: boolean,
): string {
  if (all) return denied ? "any device" : "every device";
  if (tags.length === 0) return "tagged devices";
  return `devices tagged ${anyOf.format(tags.map((tag) => tag.name))}`;
}

/**
 * Tells a policy in words. A device needs any one of the tags, and a login any one of the list. A
 * policy that denies a group says nobody in it can, since "everyone cannot" reads either way.
 */
export function policyWords(
  policy: PolicyDraft,
  names: SubjectNames,
): PolicyWords {
  const denied = policy.action === "deny";
  return {
    ...subjectWords(policy.subject, names, denied),
    where: deviceWords(policy.filter, denied),
    as: policy.logins.includes("*")
      ? "any user"
      : anyOf.format(policy.logins) || "…",
  };
}

function span(seconds: number): string {
  const [size, unit] =
    seconds % DAY === 0
      ? [DAY, "day"]
      : seconds % HOUR === 0
        ? [HOUR, "hour"]
        : [MINUTE, "minute"];
  const count = Math.max(1, Math.round(seconds / size));
  return `${count} ${unit}${count === 1 ? "" : "s"}`;
}

/**
 * The conditions on a policy, one phrase each: that it names no tag and so no device, the
 * addresses it is limited to and the re-authentication it asks for. Empty when it has none.
 */
export function policyConditions(policy: PolicyDraft): string[] {
  const conditions: string[] = [];
  if (!policy.filter.all && policy.filter.tags.length === 0)
    conditions.push("Reaches no device: it names no tag.");
  if (policy.source_ip.length > 0)
    conditions.push(`Only from ${anyOf.format(policy.source_ip)}`);
  if (policy.require_reauth)
    conditions.push(
      policy.reauth_period
        ? `Asks to confirm again after ${span(policy.reauth_period)}`
        : "Asks to confirm every time",
    );
  return conditions;
}

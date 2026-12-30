import type { ProvisioningKey } from "@/client";
import {
  ephemeralPhrase,
  expiryPhrase,
  getKeyBlockers,
  getUsageInfo,
  isLegacyKey,
  isPairingKey,
  isSystemKey,
  lastUsedPhrase,
} from "@/pages/provisioning-keys/helpers";
import { capitalize } from "@/utils/string";

/**
 * A provisioning key as the parts of a sentence, strong being what decides who gets in.
 */
export interface KeyWords {
  before: string;
  strong: string;
  after: string;
}

/**
 * Tells what happens to a device that registers with a key.
 */
export function keyWords(key: ProvisioningKey): KeyWords {
  if (isPairingKey(key))
    return {
      before: "Devices join",
      strong: "by the code they print",
      after: "",
    };
  const before = isLegacyKey(key)
    ? "Devices that give only the tenant ID"
    : "Devices that use it";
  switch (key.mode) {
    case "manual":
      return { before, strong: "wait for your approval", after: "" };
    case "webhook":
      return { before: "", strong: "Your webhook", after: "decides who joins" };
    case "allowlist":
      return {
        before: "",
        strong: "Only the identities you listed",
        after: "can join",
      };
    default:
      return { before, strong: "join right away", after: "" };
  }
}

function usage(key: ProvisioningKey): string {
  const { kind, used, limit } = getUsageInfo(key);
  if (kind !== "unlimited")
    return `${used} of ${limit} ${limit === 1 ? "device" : "devices"}`;
  if (used === 0) return "No devices yet";
  return `${used} ${used === 1 ? "device" : "devices"} so far`;
}

/**
 * What else there is to know of a key, on one line: the devices it registered, when it was last
 * used, and, for one of the user's own, when it ends and whether its devices leave.
 */
export function keyFacts(key: ProvisioningKey): string {
  return [
    usage(key),
    key.last_used_at ? capitalize(lastUsedPhrase(key)) : undefined,
    isSystemKey(key) ? undefined : capitalize(expiryPhrase(key)),
    ephemeralPhrase(key) && `Devices ${ephemeralPhrase(key)}`,
  ]
    .filter(Boolean)
    .join(" · ");
}

/**
 * Why a key lets nobody in, or undefined while it does.
 */
export function keyObstacle(key: ProvisioningKey): string | undefined {
  const { revoked, disabled, expired, overused } = getKeyBlockers(key);
  if (revoked) return "Lets nobody in: it was revoked.";
  if (disabled) return "Lets nobody in: it is disabled.";
  if (expired) return "Lets nobody in: it expired.";
  if (overused) return "Lets nobody in: it reached its limit.";
  return undefined;
}

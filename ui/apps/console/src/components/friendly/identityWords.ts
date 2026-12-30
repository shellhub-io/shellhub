import type { SshIdentity } from "@/client";
import type {
  IdentityEndOfLife,
  IdentityStatusTone,
} from "@/utils/sshIdentity";

const KEY: Record<SshIdentity["source"], string> = {
  manual: "a key added by hand",
  browser: "a browser's key",
  approval: "a key approved at login",
  cli: "a command line key",
};

/**
 * The state of the dot beside a key, for how loudly the key's end reads.
 */
export const IDENTITY_STATE = {
  dead: "bad",
  armed: "wait",
  quiet: "on",
} as const satisfies Record<IdentityStatusTone, string>;

/**
 * Whose key it is, as the subject of "signs in with".
 */
export function identityOwner(identity: SshIdentity): string {
  return identity.principal_type === "api-key"
    ? `The API key ${identity.principal_name}`
    : identity.principal_email || identity.principal_name;
}

/**
 * What the owner signs in with, naming the key of the browser in use as such.
 */
export function identityKey(
  identity: SshIdentity,
  currentBrowser: boolean,
): string {
  return currentBrowser ? "this browser's key" : KEY[identity.source];
}

/**
 * When a key that still works stops working, or undefined for one that no longer does.
 */
export function identityEnding({
  kind,
  value,
}: IdentityEndOfLife): string | undefined {
  switch (kind) {
    case "never":
      return "Never expires";
    case "expires":
      return `Expires ${value}`;
    case "single-use":
      return "Works only once";
    default:
      return undefined;
  }
}

/**
 * Why a key no longer works, or undefined for one that still does.
 */
export function identityFailure({
  kind,
}: IdentityEndOfLife): string | undefined {
  switch (kind) {
    case "expired":
      return "No longer works: it expired.";
    case "consumed":
      return "No longer works: it was good for one session.";
    default:
      return undefined;
  }
}

import type { AccessPolicySubject } from "@/client";
import { usePrincipalName } from "@/hooks/usePrincipalName";

/**
 * A resolver from a policy's subject to the words that name it in a sentence. A member or an API key
 * it does not find is "a member" or "an API key".
 */
export function useSubjectLabel(): (subject: AccessPolicySubject) => string {
  const principalName = usePrincipalName();

  return ({ type, value }) => {
    switch (type) {
      case "role":
        return `the ${value} role`;
      case "user":
        return principalName({ kind: type, id: value }) ?? "a member";
      case "api-key":
        return principalName({ kind: type, id: value }) ?? "an API key";
      default:
        return "all members";
    }
  };
}

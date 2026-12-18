import { useNamespaceMembers } from "@/hooks/useNamespaceRequests";
import { useProvisioningKeys } from "@/hooks/useProvisioningKeyRequests";
import { useAuthStore } from "@/stores/authStore";

/**
 * How to show a system tag's value: the owner's email for shellhub.io/owner and the key's name for
 * shellhub.io/provisioning-key, read from the namespace's members and provisioning keys, and the
 * value itself for every other tag. A value no member or key matches, such as one the caller may
 * not list, shows as it is. Members and keys are read only when shown names one of those two tags.
 */
export function useSystemTagLabels(shown: readonly string[]) {
  const tenantId = useAuthStore((s) => s.tenant) ?? "";
  const { members } = useNamespaceMembers(
    shown.includes("shellhub.io/owner") ? tenantId : "",
  );
  const { provisioningKeys } = useProvisioningKeys({
    enabled: shown.includes("shellhub.io/provisioning-key"),
  });

  return (tag: string, value: string): string => {
    if (tag === "shellhub.io/owner")
      return members.find((m) => m.id === value)?.email ?? value;
    if (tag === "shellhub.io/provisioning-key")
      return provisioningKeys.find((k) => k.id === value)?.name ?? value;
    return value;
  };
}

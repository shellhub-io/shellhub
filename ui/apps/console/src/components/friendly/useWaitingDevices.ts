import type { LinkProps } from "react-router-dom";
import { useNamespaceLegacy } from "@/hooks/useNamespaceLegacy";
import { useTenantRegistrationQueue } from "@/hooks/useProvisioningKeyEvents";
import { useProvisioningKeys } from "@/hooks/useProvisioningKeyRequests";
import {
  provisioningKeyDisplayName,
  provisioningKeyLink,
} from "@/pages/provisioning-keys/helpers";

/**
 * Devices waiting in one place: how many, the name of the provisioning key holding them, when one
 * does, and the link to where they are decided.
 */
export interface Waiting {
  id: string;
  count: number;
  through?: string;
  link: Pick<LinkProps, "to" | "state">;
}

/**
 * The devices waiting for approval, grouped by where they are accepted: the tenant ID queue in a
 * legacy namespace, one entry per provisioning key holding devices in a new one. Empty for a
 * member who may not accept devices, and while the namespace's mode is loading.
 */
export function useWaitingDevices(): Waiting[] {
  const legacy = useNamespaceLegacy();
  const queue = useTenantRegistrationQueue();
  const { provisioningKeys } = useProvisioningKeys({
    enabled: queue.allowed && legacy === false,
  });

  if (!queue.allowed || legacy === undefined) return [];
  if (legacy)
    return queue.waiting > 0
      ? [
          {
            id: "tenant",
            count: queue.waiting,
            link: { to: "/devices/pending" },
          },
        ]
      : [];

  return provisioningKeys
    .filter((key) => (key.pending_devices ?? 0) > 0)
    .map((key) => ({
      id: key.id,
      count: key.pending_devices ?? 0,
      through: provisioningKeyDisplayName(key),
      link: provisioningKeyLink(key),
    }));
}

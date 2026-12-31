import { useState } from "react";
import type { Namespace } from "@/client";
import { useUnverifiedDeviceCount } from "@/hooks/useDevices";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useEditNamespace } from "@/hooks/useNamespaceRequests";
import { useSettingSave } from "@/hooks/useSettingSave";

/**
 * Whether agents must sign their connections with the device key, and changing it. change applies at
 * once, except when enforcing would stop a device from connecting or that cannot be told: it then
 * sets confirming, and confirm enforces anyway. unsigned and total count the devices that cannot
 * sign, and mean nothing while counted is false.
 */
export function useSignatureEnforcement(ns: Namespace) {
  const editNs = useEditNamespace();
  const canChange = useHasPermission("NamespaceUpdate");
  const { error, saved, run } = useSettingSave(
    "Couldn't change device signature enforcement. Try again.",
  );
  const [confirming, setConfirming] = useState(false);
  const enforced = ns.settings?.require_verified_device_key ?? false;
  const unverified = useUnverifiedDeviceCount({ enabled: !enforced });
  const unsigned = unverified.count ?? 0;
  const total = Math.max(
    (ns.devices_accepted_count ?? 0) + (ns.devices_pending_count ?? 0),
    unsigned,
  );
  const counted = !unverified.isLoading && !unverified.error;
  const disabled =
    !canChange || editNs.isPending || (!enforced && unverified.isLoading);

  const save = (next: boolean) =>
    run(() =>
      editNs.mutateAsync({
        path: { tenant: ns.tenant_id },
        body: { settings: { require_verified_device_key: next } },
      }),
    );

  return {
    enforced,
    unsigned,
    total,
    counted,
    disabled,
    error,
    saved,
    confirming,
    change: (next: boolean) => {
      if (disabled) return;
      if (!next || (counted && unsigned === 0)) void save(next);
      else setConfirming(true);
    },
    confirm: () => {
      setConfirming(false);
      return save(true);
    },
    cancel: () => setConfirming(false),
  };
}

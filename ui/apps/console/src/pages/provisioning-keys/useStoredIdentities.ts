import { useState, type SetStateAction } from "react";
import { useProvisioningKey } from "@/hooks/useProvisioningKeyRequests";
import { useResetOnOpen } from "@/hooks/useResetOnOpen";

/**
 * useStoredIdentities fetches a provisioning key while open is true and fills its allowed identities
 * into a form the first time they arrive from the server after the form opens, so data cached before
 * it opened never fills it. It fills once per opening, replacing whatever the field holds, so the
 * caller keeps the field read-only while storedKey is null. setAllowedIdentities must be a state
 * setter of the calling component, since the hook calls it during render. storedKey is the key from
 * that fetch, null until it arrives and again once the form closes; error is the fetch's error
 * while no fetch runs.
 */
export function useStoredIdentities(
  open: boolean,
  name: string | null,
  setAllowedIdentities: (value: SetStateAction<string>) => void,
) {
  const stored = useProvisioningKey(name, open);
  const [openedAt, setOpenedAt] = useState<number | null>(null);
  const [filled, setFilled] = useState(false);

  useResetOnOpen(open, () => {
    setOpenedAt(stored.updatedAt);
    setFilled(false);
  });
  if (!open && openedAt !== null) setOpenedAt(null);

  const storedKey =
    openedAt !== null && stored.updatedAt > openedAt
      ? stored.provisioningKey
      : null;
  if (open && !filled && storedKey) {
    setFilled(true);
    setAllowedIdentities((storedKey.allowed_identities ?? []).join("\n"));
  }

  return { storedKey, error: stored.error };
}

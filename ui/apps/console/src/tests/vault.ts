import { onTestFinished } from "vitest";
import { useVaultStore } from "@/stores/vaultStore";
import type { VaultKeyEntry } from "@/types/vault";

const MASTER_PASSWORD = "correct horse battery staple";

/**
 * Creates a local vault through the real store and Web Crypto, then puts keys in the unlocked
 * store. The keys are not stored until an action writes the vault. When the test finishes, the
 * vault is locked and localStorage is cleared. Throws when the store does not reach "unlocked", so
 * no test runs against a vault that failed to open.
 */
export async function openVault(keys: VaultKeyEntry[] = []): Promise<void> {
  onTestFinished(() => {
    useVaultStore.getState().lock();
    localStorage.clear();
  });
  await useVaultStore.getState().initialize(MASTER_PASSWORD, "local");
  const { status, error } = useVaultStore.getState();
  if (status !== "unlocked") throw new Error(error ?? `vault is ${status}`);
  useVaultStore.setState({ keys });
}

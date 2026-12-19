import { LockClosedIcon } from "@heroicons/react/24/outline";
import { Button } from "@shellhub/design-system/primitives";
import { useState, useEffect, useId, SubmitEvent } from "react";
import BaseDialog from "@/components/common/BaseDialog";
import DialogHeader from "@/components/common/DialogHeader";
import PasswordField from "@/components/common/fields/PasswordField";
import { useVaultStore } from "@/stores/vaultStore";

interface Props {
  open: boolean;
  onClose: () => void;
}

interface FormProps extends Props {
  instanceId: string;
}

function UnlockForm({ open, onClose, instanceId }: FormProps) {
  const loading = useVaultStore((s) => s.loading);
  const error = useVaultStore((s) => s.error);
  const unlock = useVaultStore((s) => s.unlock);
  const clearError = useVaultStore((s) => s.clearError);
  const [password, setPassword] = useState("");

  useEffect(() => {
    if (open) clearError();
  }, [open, clearError]);

  const canSubmit = password.length > 0 && !loading;

  const handleSubmit = async (e: SubmitEvent) => {
    e.preventDefault();
    if (!canSubmit) return;
    await unlock(password);
    if (useVaultStore.getState().status === "unlocked") {
      onClose();
    }
  };

  return (
    <div>
      <DialogHeader
        icon={<LockClosedIcon />}
        title="Unlock vault"
        description="Enter your master password to reach your keys."
        titleId={`vault-unlock-title-${instanceId}`}
        descriptionId={`vault-unlock-title-${instanceId}-description`}
        onClose={onClose}
      />
      <div className="px-6 pb-6">
        <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
          <PasswordField
            id={`${instanceId}-password`}
            label="Master Password"
            value={password}
            onChange={setPassword}
            placeholder="Enter your master password"
            suppressPasswordManager
            error={error ?? undefined}
            errorRole="alert"
          />

          <div className="flex justify-end gap-2 pt-2">
            <Button variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={!canSubmit} loading={loading}>
              Unlock
            </Button>
          </div>
        </form>
      </div>
    </div>
  );
}

/**
 * Asks for the vault passphrase and closes once the vault unlocks.
 */
export default function VaultUnlockDialog({ open, onClose }: Props) {
  const instanceId = useId();
  const titleId = `vault-unlock-title-${instanceId}`;

  return (
    <BaseDialog
      open={open}
      onClose={onClose}
      size="sm"
      aria-labelledby={titleId}
      aria-describedby={`${titleId}-description`}
    >
      <UnlockForm
        key={String(open)}
        open={open}
        onClose={onClose}
        instanceId={instanceId}
      />
    </BaseDialog>
  );
}

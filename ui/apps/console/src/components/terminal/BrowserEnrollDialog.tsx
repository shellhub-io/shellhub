import { useState } from "react";
import { FingerPrintIcon } from "@heroicons/react/24/outline";
import { useResetOnOpen } from "@/hooks/useResetOnOpen";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import InputField from "@/components/common/fields/InputField";
import { NAME_MAX_LENGTH } from "@/utils/validation";
import {
  isIdentityLimitReached,
  SSH_IDENTITY_LIMIT_MESSAGE,
} from "@/utils/sshIdentity";

/**
 * Enrols this browser as an SSH identity. The key is generated here and its private half never
 * leaves the browser, which is what the dialog has to make clear before it is accepted.
 */
export default function BrowserEnrollDialog({
  open,
  defaultName,
  onClose,
  onConfirm,
}: {
  open: boolean;
  defaultName: string;
  onClose: () => void;
  onConfirm: (name: string) => Promise<void>;
}) {
  const [name, setName] = useState(defaultName);
  const [error, setError] = useState<string | null>(null);

  useResetOnOpen(open, () => {
    setName(defaultName);
    setError(null);
  });

  const handleConfirm = async () => {
    setError(null);
    try {
      await onConfirm(name.trim() || defaultName);
    } catch (err: unknown) {
      setError(
        isIdentityLimitReached(err)
          ? SSH_IDENTITY_LIMIT_MESSAGE
          : "Could not register this browser. Please try again.",
      );
    }
  };

  return (
    <ConfirmDialog
      open={open}
      onClose={onClose}
      onConfirm={handleConfirm}
      icon={<FingerPrintIcon />}
      title="Register this browser"
      description="To connect from here, ShellHub registers this browser as an SSH identity: a key that never leaves it. You can revoke it any time in SSH Identities."
      confirmLabel="Register and connect"
      variant="primary"
      errorMessage={error}
    >
      <InputField
        id="browser-enroll-name"
        label="Name"
        value={name}
        onChange={setName}
        maxLength={NAME_MAX_LENGTH}
        placeholder={defaultName}
      />
    </ConfirmDialog>
  );
}

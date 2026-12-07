import { useMutation } from "@tanstack/react-query";
import { useState, FormEvent } from "react";
import { TicketIcon } from "@heroicons/react/24/outline";
import { Button, WindowChrome } from "@shellhub/design-system/primitives";
import { isSdkError } from "@/api/errors";
import { useResetOnOpen } from "@/hooks/useResetOnOpen";
import { buildInstallCommand } from "@/utils/installCommand";
import CopyButton from "@/components/common/CopyButton";
import SecretReveal from "@/components/common/SecretReveal";
import Modal from "@/components/common/Modal";
import { provisioningKeyCreateMutation } from "@/client";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { LABEL } from "@/utils/styles";
import { KEY_NAME_HINT, validateKeyName } from "@/utils/validation";
import { keyExpiryPayload } from "@/utils/date";
import ExpirationField from "./ExpirationField";
import UsageLimitField from "./UsageLimitField";
import ProvisioningKeyFields from "./ProvisioningKeyFields";
import {
  DEFAULT_PROVISIONING_KEY_FORM_VALUES,
  useProvisioningKeyForm,
} from "./useProvisioningKeyForm";

/**
 * Creates a provisioning key and shows it with its install command. onCreated receives the new
 * key's trimmed name, so the caller can select it in its list.
 */
function CreateProvisioningKeyModal({
  open,
  onClose,
  onCreated,
}: {
  open: boolean;
  onClose: () => void;
  onCreated?: (name: string) => void;
}) {
  const invalidateKeys = useInvalidateByIds("provisioningKeyList");
  const createKey = useMutation({
    ...provisioningKeyCreateMutation(),
    onSuccess: invalidateKeys,
  });
  const form = useProvisioningKeyForm();
  const [expiresIn, setExpiresIn] = useState("30");
  const [generatedKey, setGeneratedKey] = useState("");
  const { name, mode, modeError, nameError, submitting } = form;

  useResetOnOpen(open, () => {
    form.reset(DEFAULT_PROVISIONING_KEY_FORM_VALUES);
    setExpiresIn("30");
    setGeneratedKey("");
  });

  const handleSubmit = async (e?: FormEvent) => {
    e?.preventDefault();
    const validationError = validateKeyName(name.trim());
    if (validationError) {
      form.setNameError(validationError);
      return;
    }
    if (modeError) {
      form.setError(modeError);
      return;
    }
    form.setSubmitting(true);
    form.setNameError(null);
    form.setError("");
    try {
      const result = await createKey.mutateAsync({
        body: {
          name: name.trim(),
          mode,
          ...(mode === "webhook"
            ? {
                webhook_url: form.webhookUrl.trim(),
                webhook_secret: form.webhookSecret,
                webhook_timeout: form.webhookTimeout,
                webhook_callback_ttl: form.webhookCallbackTtl,
              }
            : {}),
          ...(mode === "allowlist"
            ? { allowed_identities: form.identityList }
            : {}),
          ...keyExpiryPayload(expiresIn),
          usage_limit: form.usageLimit,
          ephemeral: form.ephemeral,
          ...(form.ephemeral
            ? { ephemeral_timeout: form.ephemeralTimeout }
            : {}),
          replace_offline_devices: form.replaceOfflineDevices,
          tags: form.tags,
        },
      });
      setGeneratedKey(result.key);
      onCreated?.(name.trim());
    } catch (err) {
      if (isSdkError(err) && err.status === 409) {
        form.setNameError("A key with that name already exists.");
      } else if (isSdkError(err) && err.status === 400) {
        form.setNameError(KEY_NAME_HINT);
      } else {
        form.setError(
          "Couldn't create the Provisioning Key. Please review the values and try again.",
        );
      }
    } finally {
      form.setSubmitting(false);
    }
  };

  const installCommand = buildInstallCommand(
    `PROVISIONING_KEY=${generatedKey}`,
    window.location.origin,
  );

  return (
    <Modal
      open={open}
      onClose={onClose}
      icon={<TicketIcon />}
      title="Create provisioning key"
      description="Devices installed with this key register in this namespace on their own."
      footer={
        generatedKey ? (
          <Button variant="primary" onClick={onClose}>
            Done
          </Button>
        ) : (
          <>
            <Button variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <Button
              variant="primary"
              onClick={() => void handleSubmit()}
              disabled={
                submitting || !!nameError || !!modeError || !name.trim()
              }
              loading={submitting}
              icon={<TicketIcon className="w-4 h-4" strokeWidth={2} />}
            >
              Create Provisioning Key
            </Button>
          </>
        )
      }
    >
      {generatedKey ? (
        <div className="space-y-5">
          <SecretReveal
            title="Provisioning Key Created"
            note="Copy it now. You can also reveal it again later from the list."
            label="Your Provisioning Key"
            value={generatedKey}
          />
          <div>
            <span className={LABEL}>Install with this key</span>
            <WindowChrome
              variant="terminal"
              size="sm"
              titleBarSlot={<CopyButton text={installCommand} showLabel />}
            >
              <pre className="text-accent-cyan whitespace-pre overflow-x-auto">
                <span className="text-text-muted select-none">$ </span>
                {installCommand}
              </pre>
            </WindowChrome>
          </div>
        </div>
      ) : (
        <form onSubmit={(e) => void handleSubmit(e)} className="space-y-5">
          <ProvisioningKeyFields form={form} idPrefix="create-provisioning-key">
            <ExpirationField
              expiresIn={expiresIn}
              onExpiresInChange={setExpiresIn}
            />
            <UsageLimitField
              value={form.usageLimit}
              onChange={form.setUsageLimit}
            />
          </ProvisioningKeyFields>
        </form>
      )}
    </Modal>
  );
}

export default CreateProvisioningKeyModal;

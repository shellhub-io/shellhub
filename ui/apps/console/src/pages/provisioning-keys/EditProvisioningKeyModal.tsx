import { CheckIcon, PencilSquareIcon } from "@heroicons/react/24/outline";
import { Button, Callout } from "@shellhub/design-system/primitives";
import { useState, type SubmitEvent } from "react";
import { isSdkError } from "@/api/errors";
import { type ProvisioningKey, type ProvisioningKeyUpdate } from "@/client";
import Modal from "@/components/common/Modal";
import { useUpdateProvisioningKey } from "@/hooks/useProvisioningKeyRequests";
import { useResetOnOpen } from "@/hooks/useResetOnOpen";
import { validateKeyName } from "@/utils/validation";
import ExpirationField from "./ExpirationField";
import { getRemainingDays, keyExpiryUpdatePayload } from "./helpers";
import { type ProvisioningKeyMode } from "./ModeField";
import ProvisioningKeyFields from "./ProvisioningKeyFields";
import UsageLimitField from "./UsageLimitField";
import {
  DEFAULT_PROVISIONING_KEY_FORM_VALUES,
  useProvisioningKeyForm,
} from "./useProvisioningKeyForm";
import { useStoredIdentities } from "./useStoredIdentities";

/**
 * Edits a provisioning key's name and limits. The key itself is not re-issued.
 */
function EditProvisioningKeyModal({
  provisioningKey,
  onClose,
}: {
  provisioningKey: ProvisioningKey | null;
  onClose: () => void;
}) {
  const updateKey = useUpdateProvisioningKey();
  const open = provisioningKey !== null;
  const alreadyWebhook = provisioningKey?.mode === "webhook";
  const form = useProvisioningKeyForm({ secretOptional: alreadyWebhook });
  const [expiresIn, setExpiresIn] = useState("-1");
  const [expiryTouched, setExpiryTouched] = useState(false);
  const [isExpired, setIsExpired] = useState(false);
  const { name, mode, modeError, nameError, submitting, usageLimit } = form;

  const usedTimes = provisioningKey?.used_times ?? 0;
  const usageLimitError =
    usageLimit !== 0 && usageLimit < usedTimes
      ? `Limit can't be below the ${usedTimes} device${usedTimes === 1 ? "" : "s"} already registered with this key.`
      : "";

  useResetOnOpen(open, () => {
    form.reset({
      name: provisioningKey?.name ?? DEFAULT_PROVISIONING_KEY_FORM_VALUES.name,
      mode:
        (provisioningKey?.mode as ProvisioningKeyMode) ??
        DEFAULT_PROVISIONING_KEY_FORM_VALUES.mode,
      webhookUrl:
        provisioningKey?.webhook_url ??
        DEFAULT_PROVISIONING_KEY_FORM_VALUES.webhookUrl,
      webhookSecret: DEFAULT_PROVISIONING_KEY_FORM_VALUES.webhookSecret,
      allowedIdentities: DEFAULT_PROVISIONING_KEY_FORM_VALUES.allowedIdentities,
      webhookTimeout:
        provisioningKey?.webhook_timeout ||
        DEFAULT_PROVISIONING_KEY_FORM_VALUES.webhookTimeout,
      webhookCallbackTtl:
        provisioningKey?.webhook_callback_ttl ||
        DEFAULT_PROVISIONING_KEY_FORM_VALUES.webhookCallbackTtl,
      usageLimit:
        provisioningKey?.usage_limit ??
        DEFAULT_PROVISIONING_KEY_FORM_VALUES.usageLimit,
      ephemeral:
        provisioningKey?.ephemeral ??
        DEFAULT_PROVISIONING_KEY_FORM_VALUES.ephemeral,
      ephemeralTimeout:
        provisioningKey?.ephemeral_timeout ||
        DEFAULT_PROVISIONING_KEY_FORM_VALUES.ephemeralTimeout,
      replaceOfflineDevices:
        provisioningKey?.replace_offline_devices ??
        DEFAULT_PROVISIONING_KEY_FORM_VALUES.replaceOfflineDevices,
      tags: provisioningKey?.tags ?? DEFAULT_PROVISIONING_KEY_FORM_VALUES.tags,
    });
    const { days, expired } = getRemainingDays(provisioningKey?.expires_at);
    setExpiresIn(days);
    setExpiryTouched(false);
    setIsExpired(expired);
  });

  const identities = useStoredIdentities(
    open,
    provisioningKey?.name ?? null,
    form.setAllowedIdentities,
  );
  const identitiesMissing = mode === "allowlist" && !identities.storedKey;

  const handleExpiresInChange = (value: string) => {
    setExpiresIn(value);
    setExpiryTouched(true);
    setIsExpired(false);
  };

  const handleSubmit = async (e?: SubmitEvent) => {
    e?.preventDefault();
    if (!provisioningKey) return;
    const validationError = validateKeyName(name.trim());
    if (validationError) {
      form.setNameError(validationError);
      return;
    }
    if (usageLimitError) {
      return;
    }
    if (modeError) {
      form.setError(modeError);
      return;
    }
    if (identitiesMissing) {
      return;
    }
    form.setSubmitting(true);
    form.setNameError(null);
    form.setError("");
    try {
      const modeBody: ProvisioningKeyUpdate = {
        mode,
        ...(mode === "webhook"
          ? {
              webhook_url: form.webhookUrl.trim(),
              webhook_timeout: form.webhookTimeout,
              webhook_callback_ttl: form.webhookCallbackTtl,
              ...(form.webhookSecret
                ? { webhook_secret: form.webhookSecret }
                : {}),
            }
          : {}),
        ...(mode === "allowlist"
          ? { allowed_identities: form.identityList }
          : {}),
      };
      const body: ProvisioningKeyUpdate = {
        ...modeBody,
        name: name.trim(),
        usage_limit: usageLimit,
        ...(expiryTouched ? keyExpiryUpdatePayload(expiresIn) : {}),
        tags: form.tags,
        ephemeral: form.ephemeral,
        ...(form.ephemeral ? { ephemeral_timeout: form.ephemeralTimeout } : {}),
        replace_offline_devices: form.replaceOfflineDevices,
      };

      await updateKey.mutateAsync({
        path: { key: provisioningKey.name },
        body,
      });
      onClose();
    } catch (err) {
      if (isSdkError(err) && err.status === 409) {
        form.setNameError("A key with that name already exists.");
      } else {
        form.setError(
          "Couldn't save the changes. Please review the values and try again.",
        );
      }
    } finally {
      form.setSubmitting(false);
    }
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      icon={<PencilSquareIcon />}
      title="Edit provisioning key"
      description="Change how this key registers devices."
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button
            onClick={() => void handleSubmit()}
            disabled={
              identitiesMissing ||
              !!modeError ||
              !!nameError ||
              !!usageLimitError ||
              !name.trim()
            }
            loading={submitting}
            icon={<CheckIcon className="w-4 h-4" strokeWidth={2} />}
          >
            Save
          </Button>
        </>
      }
    >
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-5">
        <ProvisioningKeyFields
          form={form}
          idPrefix="edit-provisioning-key"
          isEditing={alreadyWebhook}
          panelKey={provisioningKey?.name}
          allowedIdentitiesUnavailable={
            !identities.storedKey
              ? identities.error
                ? "Couldn't load this key's allowed identities. Close and try again."
                : "Loading this key's allowed identities…"
              : undefined
          }
        >
          <div>
            {isExpired && (
              <Callout variant="warning" className="mb-3">
                This key has expired. Set a new expiration to resume
                registrations.
              </Callout>
            )}
            <ExpirationField
              expiresIn={expiresIn}
              onExpiresInChange={handleExpiresInChange}
            />
          </div>
          <div className="space-y-1.5">
            <UsageLimitField value={usageLimit} onChange={form.setUsageLimit} />
            {usageLimitError && (
              <p className="text-2xs text-accent-red">{usageLimitError}</p>
            )}
          </div>
        </ProvisioningKeyFields>
      </form>
    </Modal>
  );
}

export default EditProvisioningKeyModal;

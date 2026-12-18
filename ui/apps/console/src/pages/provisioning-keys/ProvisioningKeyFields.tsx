import { type ReactNode } from "react";
import InputField from "@/components/common/fields/InputField";
import TagsSelector from "@/components/common/fields/TagsSelector";
import { KEY_NAME_MAX_LENGTH } from "@/utils/validation";
import EphemeralField from "./EphemeralField";
import ReplaceOfflineDevicesField from "./ReplaceOfflineDevicesField";
import ModeField from "./ModeField";
import { type ProvisioningKeyForm } from "./useProvisioningKeyForm";

/**
 * ProvisioningKeyFields renders the provisioning key fields that the create and edit modals share,
 * bound to form. children go between the mode and the ephemeral fields. Element ids start with
 * idPrefix. allowedIdentitiesUnavailable, when set, disables the allowed identities field and
 * says why.
 */
function ProvisioningKeyFields({
  form,
  idPrefix,
  isEditing,
  panelKey,
  allowedIdentitiesUnavailable,
  children,
}: {
  form: ProvisioningKeyForm;
  idPrefix: string;
  isEditing?: boolean;
  panelKey?: string;
  allowedIdentitiesUnavailable?: string;
  children: ReactNode;
}) {
  return (
    <>
      <InputField
        id={`${idPrefix}-name`}
        label="Name"
        value={form.name}
        onChange={form.handleNameChange}
        onBlur={form.handleNameBlur}
        placeholder="e.g. fleet-provisioning"
        error={form.nameError || undefined}
        maxLength={KEY_NAME_MAX_LENGTH}
      />
      <ModeField
        idPrefix={idPrefix}
        mode={form.mode}
        onModeChange={form.setMode}
        webhookUrl={form.webhookUrl}
        onWebhookUrlChange={form.setWebhookUrl}
        webhookSecret={form.webhookSecret}
        onWebhookSecretChange={form.setWebhookSecret}
        allowedIdentities={form.allowedIdentities}
        onAllowedIdentitiesChange={form.setAllowedIdentities}
        webhookTimeout={form.webhookTimeout}
        onWebhookTimeoutChange={form.setWebhookTimeout}
        webhookCallbackTtl={form.webhookCallbackTtl}
        onWebhookCallbackTtlChange={form.setWebhookCallbackTtl}
        isEditing={isEditing}
        panelKey={panelKey}
        allowedIdentitiesUnavailable={allowedIdentitiesUnavailable}
      />
      {children}
      <EphemeralField
        id={`${idPrefix}-ephemeral`}
        enabled={form.ephemeral}
        onEnabledChange={form.setEphemeral}
        timeout={form.ephemeralTimeout}
        onTimeoutChange={form.setEphemeralTimeout}
      />
      <ReplaceOfflineDevicesField
        id={`${idPrefix}-replace-offline-devices`}
        checked={form.replaceOfflineDevices}
        onChange={form.setReplaceOfflineDevices}
      />
      <TagsSelector
        id={`${idPrefix}-tags`}
        label="Tags"
        selected={form.tags}
        onChange={form.setTags}
        withValues="set"
        hint="Tags applied to every device registered with this key. Give a tag a value to set it on each device."
      />
      {form.error && <p className="text-2xs text-accent-red">{form.error}</p>}
    </>
  );
}

export default ProvisioningKeyFields;

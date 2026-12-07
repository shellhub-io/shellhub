import { useState } from "react";
import { validateKeyName } from "@/utils/validation";
import { type ProvisioningKeyMode } from "./ModeField";
import { parseAllowedIdentities, validateModeConfig } from "./helpers";

interface ProvisioningKeyFormValues {
  name: string;
  mode: ProvisioningKeyMode;
  webhookUrl: string;
  webhookSecret: string;
  allowedIdentities: string;
  webhookTimeout: number;
  webhookCallbackTtl: number;
  usageLimit: number;
  ephemeral: boolean;
  ephemeralTimeout: number;
  replaceOfflineDevices: boolean;
  tags: string[];
}

/**
 * DEFAULT_PROVISIONING_KEY_FORM_VALUES holds the values a new provisioning key starts with:
 * automatic mode, no usage limit, no ephemeral removal, replacement of offline devices on, and no
 * tags.
 */
export const DEFAULT_PROVISIONING_KEY_FORM_VALUES: ProvisioningKeyFormValues = {
  name: "",
  mode: "automatic",
  webhookUrl: "",
  webhookSecret: "",
  allowedIdentities: "",
  webhookTimeout: 5,
  webhookCallbackTtl: 3600,
  usageLimit: 0,
  ephemeral: false,
  ephemeralTimeout: 10,
  replaceOfflineDevices: true,
  tags: [],
};

/**
 * useProvisioningKeyForm holds the fields that the create and edit provisioning key modals share,
 * with their name and mode validation. modeError is the validateModeConfig message for the current values, or "" when
 * they are valid; secretOptional lets webhook mode keep an empty secret. reset sets every field to
 * values and clears nameError and error; it does not touch submitting.
 */
export function useProvisioningKeyForm({
  secretOptional,
}: { secretOptional?: boolean } = {}) {
  const defaults = DEFAULT_PROVISIONING_KEY_FORM_VALUES;
  const [name, setName] = useState(defaults.name);
  const [mode, setMode] = useState<ProvisioningKeyMode>(defaults.mode);
  const [webhookUrl, setWebhookUrl] = useState(defaults.webhookUrl);
  const [webhookSecret, setWebhookSecret] = useState(defaults.webhookSecret);
  const [allowedIdentities, setAllowedIdentities] = useState(
    defaults.allowedIdentities,
  );
  const [webhookTimeout, setWebhookTimeout] = useState(defaults.webhookTimeout);
  const [webhookCallbackTtl, setWebhookCallbackTtl] = useState(
    defaults.webhookCallbackTtl,
  );
  const [usageLimit, setUsageLimit] = useState(defaults.usageLimit);
  const [ephemeral, setEphemeral] = useState(defaults.ephemeral);
  const [ephemeralTimeout, setEphemeralTimeout] = useState(
    defaults.ephemeralTimeout,
  );
  const [replaceOfflineDevices, setReplaceOfflineDevices] = useState(
    defaults.replaceOfflineDevices,
  );
  const [tags, setTags] = useState<string[]>(defaults.tags);
  const [submitting, setSubmitting] = useState(false);
  const [nameError, setNameError] = useState<string | null>(null);
  const [error, setError] = useState("");

  const identityList = parseAllowedIdentities(allowedIdentities);
  const modeError = validateModeConfig(
    mode,
    webhookUrl,
    webhookSecret,
    identityList,
    { secretOptional, webhookTimeout, webhookCallbackTtl },
  );

  const reset = (values: ProvisioningKeyFormValues) => {
    setName(values.name);
    setMode(values.mode);
    setWebhookUrl(values.webhookUrl);
    setWebhookSecret(values.webhookSecret);
    setAllowedIdentities(values.allowedIdentities);
    setWebhookTimeout(values.webhookTimeout);
    setWebhookCallbackTtl(values.webhookCallbackTtl);
    setUsageLimit(values.usageLimit);
    setEphemeral(values.ephemeral);
    setEphemeralTimeout(values.ephemeralTimeout);
    setReplaceOfflineDevices(values.replaceOfflineDevices);
    setTags(values.tags);
    setNameError(null);
    setError("");
  };

  const handleNameChange = (value: string) => {
    setName(value);
    if (nameError) setNameError(validateKeyName(value.trim()));
  };

  const handleNameBlur = () => {
    if (name) setNameError(validateKeyName(name.trim()));
  };

  return {
    name,
    mode,
    setMode,
    webhookUrl,
    setWebhookUrl,
    webhookSecret,
    setWebhookSecret,
    allowedIdentities,
    setAllowedIdentities,
    webhookTimeout,
    setWebhookTimeout,
    webhookCallbackTtl,
    setWebhookCallbackTtl,
    usageLimit,
    setUsageLimit,
    ephemeral,
    setEphemeral,
    ephemeralTimeout,
    setEphemeralTimeout,
    replaceOfflineDevices,
    setReplaceOfflineDevices,
    tags,
    setTags,
    submitting,
    setSubmitting,
    nameError,
    setNameError,
    error,
    setError,
    identityList,
    modeError,
    reset,
    handleNameChange,
    handleNameBlur,
  };
}

/**
 * ProvisioningKeyForm is what useProvisioningKeyForm returns. name has no plain setter:
 * handleNameChange updates it and revalidates only once nameError is set, and handleNameBlur
 * validates a non-empty name.
 */
export type ProvisioningKeyForm = ReturnType<typeof useProvisioningKeyForm>;

import { useMutation } from "@tanstack/react-query";
import { isSdkError } from "@/api/errors";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { createInstanceApiKeyMutation } from "@/client";
import GenerateApiKeyModal from "@/components/common/GenerateApiKeyModal";
import {
  FormInputField,
  FormRadioGroupField,
} from "@/components/common/fields/rhf";
import RadioPill from "@/components/common/fields/RadioPill";
import { useDrawerForm } from "@/hooks/useDrawerForm";
import { KEY_NAME_MAX_LENGTH } from "@/utils/validation";
import {
  generateInstanceKeySchema,
  GENERATE_INSTANCE_KEY_DEFAULTS,
  buildGenerateInstanceKeyBody,
  INSTANCE_KEY_EXPIRY_OPTIONS,
  type GenerateInstanceKeyFormValues,
} from "./schemas";

/**
 * Creates an instance API key and shows it. This is the only time the secret is readable, so the
 * modal has to present it before it can be closed.
 */
function GenerateInstanceKeyModal({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const invalidateKeys = useInvalidateByIds("listInstanceApiKeys");
  const createKey = useMutation({
    ...createInstanceApiKeyMutation(),
    onSuccess: invalidateKeys,
  });
  const form = useDrawerForm(
    open,
    generateInstanceKeySchema,
    GENERATE_INSTANCE_KEY_DEFAULTS,
  );
  const { control, setError } = form;

  const generate = async (values: GenerateInstanceKeyFormValues) => {
    const result = await createKey.mutateAsync({
      body: buildGenerateInstanceKeyBody(values),
    });
    return result.id;
  };

  const onGenerateError = (err: unknown) => {
    if (isSdkError(err) && err.status === 409) {
      setError("name", { message: "That name is already taken." });
    } else {
      setError("root", {
        message: "Failed to generate the instance API key.",
      });
    }
  };

  return (
    <GenerateApiKeyModal
      open={open}
      onClose={onClose}
      form={form}
      generate={generate}
      onGenerateError={onGenerateError}
      title="Generate instance API key"
      description="Instance API keys let automation act as an instance administrator."
      submitLabel="Generate"
      revealTitle="Instance API Key Generated"
      revealLabel="Your Instance API Key"
    >
      <FormInputField
        name="name"
        control={control}
        id="generate-instance-key-name"
        label="Name"
        placeholder="e.g. billing-export"
        maxLength={KEY_NAME_MAX_LENGTH}
      />
      <FormRadioGroupField
        name="expiresAt"
        control={control}
        label="Expiration"
        containerClassName="flex flex-wrap gap-1.5"
      >
        {INSTANCE_KEY_EXPIRY_OPTIONS.map((opt) => (
          <RadioPill
            key={opt.value}
            value={String(opt.value)}
            label={opt.label}
          />
        ))}
      </FormRadioGroupField>
    </GenerateApiKeyModal>
  );
}

export default GenerateInstanceKeyModal;

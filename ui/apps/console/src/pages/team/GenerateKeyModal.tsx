import { isSdkError } from "@/api/errors";
import RadioPill from "@/components/common/fields/RadioPill";
import {
  FormInputField,
  FormRadioGroupField,
} from "@/components/common/fields/rhf";
import GenerateApiKeyModal from "@/components/common/GenerateApiKeyModal";
import { useCreateApiKey } from "@/hooks/useApiKeyRequests";
import { useDrawerForm } from "@/hooks/useDrawerForm";
import { KEY_NAME_HINT, KEY_NAME_MAX_LENGTH } from "@/utils/validation";
import { FormRoleSelector } from "./constants";
import { EXPIRY_OPTIONS } from "./helpers";
import {
  generateKeySchema,
  GENERATE_KEY_DEFAULTS,
  buildGenerateKeyBody,
  type GenerateKeyFormValues,
} from "./schemas";

/**
 * Creates an API key and shows it. This is the only time the secret is readable, so the modal
 * has to present it before it can be closed.
 */
function GenerateKeyModal({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const createKey = useCreateApiKey();
  const form = useDrawerForm(open, generateKeySchema, GENERATE_KEY_DEFAULTS);
  const { control, setError } = form;

  const generate = async (values: GenerateKeyFormValues) => {
    const result = await createKey.mutateAsync({
      body: buildGenerateKeyBody(values),
    });
    return result.key;
  };

  const onGenerateError = (err: unknown) => {
    if (isSdkError(err) && err.status === 400) {
      setError("name", { message: KEY_NAME_HINT });
    } else {
      setError("root", {
        message: "Failed to generate API key. The name may already exist.",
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
      title="Generate API key"
      description="An API key lets scripts and integrations call the API as this namespace."
      submitLabel="Generate Key"
      revealTitle="API Key Generated"
      revealLabel="Your API Key"
    >
      <FormInputField
        name="name"
        control={control}
        id="generate-key-name"
        label="Name"
        placeholder="e.g. ci-pipeline"
        maxLength={KEY_NAME_MAX_LENGTH}
      />
      <FormRoleSelector name="role" control={control} />
      <FormRadioGroupField
        name="expiresIn"
        control={control}
        label="Expiration"
        containerClassName="flex flex-wrap gap-1.5"
      >
        {EXPIRY_OPTIONS.map((opt) => (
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

export default GenerateKeyModal;

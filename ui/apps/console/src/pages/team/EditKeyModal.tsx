import {
  PencilSquareIcon,
} from "@heroicons/react/24/outline";
import { useMutation } from "@tanstack/react-query";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { apiKeyUpdateMutation, type ApiKey } from "@/client";
import FormModal from "@/components/common/FormModal";
import { FormInputField } from "@/components/common/fields/rhf";
import { useDrawerForm } from "@/hooks/useDrawerForm";
import { KEY_NAME_MAX_LENGTH } from "@/utils/validation";
import { FormRoleSelector } from "./constants";
import {
  editKeySchema,
  buildEditKeyDefaults,
  buildEditKeyBody,
  type EditKeyFormValues,
} from "./schemas";

/**
 * Edits an API key's name and role. The secret is not re-issued, so an edit cannot recover a key
 * that was never saved. An MCP connection's name is read-only.
 */
function EditKeyModal({
  open,
  onClose,
  apiKey,
}: {
  open: boolean;
  onClose: () => void;
  apiKey: ApiKey | null;
}) {
  const invalidateKeys = useInvalidateByIds("apiKeyList");
  const updateKey = useMutation({
    ...apiKeyUpdateMutation(),
    onSuccess: invalidateKeys,
  });
  const keepsName = apiKey?.type === "mcp";
  const defaults = buildEditKeyDefaults(apiKey);
  const form = useDrawerForm(open, editKeySchema, defaults);
  const { control, setError, clearErrors } = form;

  const onValid = async (values: EditKeyFormValues) => {
    if (!apiKey) return;
    clearErrors("root");
    try {
      await updateKey.mutateAsync({
        path: { key: apiKey.name },
        body: buildEditKeyBody(values),
      });
      onClose();
    } catch (err: unknown) {
      setError("root", {
        message:
          err instanceof Error ? err.message : "Failed to update API key.",
      });
    }
  };

  return (
    <FormModal
      size="sm"
      form={form}
      onSubmit={onValid}
      open={open}
      onClose={onClose}
      icon={<PencilSquareIcon />}
      title="Edit API key"
      description="Change the key's name and role. Its value stays the same, so integrations using it keep working."
      submitLabel="Save changes"
    >
      <FormInputField
        name="name"
        control={control}
        id="edit-key-name"
        label="Name"
        maxLength={KEY_NAME_MAX_LENGTH}
        readOnly={keepsName}
        hint={
          keepsName
            ? "An MCP connection keeps its name: it names the file its AI client keeps its SSH key in."
            : undefined
        }
      />
      <FormRoleSelector name="role" control={control} />
    </FormModal>
  );
}

export default EditKeyModal;

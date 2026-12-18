import { useMutation } from "@tanstack/react-query";
import { useWatch } from "react-hook-form";
import {
  INVALID_KEY_OR_PATTERN_MESSAGE,
  INVALID_PATTERN_MESSAGE,
  isSdkError,
} from "@/api/errors";
import {
  UserGroupIcon,
  UserIcon,
  TagIcon,
  ClipboardDocumentListIcon,
  KeyIcon,
} from "@heroicons/react/24/outline";
import { DevicesIcon } from "@shellhub/design-system/primitives";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import {
  createPublicKeyMutation,
  updatePublicKeyMutation,
  type PublicKeyResponse,
} from "@/client";
import RadioCard from "@/components/common/fields/RadioCard";
import FormModal from "@/components/common/FormModal";
import {
  FormInputField,
  FormRadioGroupField,
  FormTagsSelector,
} from "@/components/common/fields/rhf";
import { useDrawerForm } from "@/hooks/useDrawerForm";
import KeyDataInput from "./KeyDataInput";
import {
  DEFAULT_VALUES,
  buildKeyBody,
  buildKeyDefaults,
  keySchema,
  type KeyFormValues,
} from "./keySchema";

/**
 * Creates or edits a public key. On edit the key material itself is fixed — only its name and
 * filters can change — because the fingerprint is what devices trust.
 */
export default function KeyModal({
  open,
  editKey,
  onClose,
}: {
  open: boolean;
  editKey: PublicKeyResponse | null;
  onClose: () => void;
}) {
  const invalidateKeys = useInvalidateByIds("getPublicKeys");
  const createKey = useMutation({
    ...createPublicKeyMutation(),
    onSuccess: invalidateKeys,
  });
  const updateKey = useMutation({
    ...updatePublicKeyMutation(),
    onSuccess: invalidateKeys,
  });
  const isEdit = !!editKey;

  const schema = keySchema(isEdit ? "edit" : "create");

  const form = useDrawerForm(
    open,
    schema,
    editKey ? buildKeyDefaults(editKey) : DEFAULT_VALUES,
  );
  const { control, setError, setValue, getValues } = form;

  const usernameOption = useWatch({ control, name: "usernameOption" });
  const filterOption = useWatch({ control, name: "filterOption" });

  const handleFileName = (filename: string) => {
    if (!getValues("name").trim())
      setValue("name", filename || "Imported Public Key", {
        shouldValidate: true,
      });
  };

  const onSubmit = async (values: KeyFormValues) => {
    try {
      if (isEdit && editKey) {
        const body = buildKeyBody(values);
        await updateKey.mutateAsync({
          path: { fingerprint: editKey.fingerprint },
          body: {
            name: body.name,
            username: body.username,
            filter: body.filter,
          },
        });
      } else {
        await createKey.mutateAsync({ body: buildKeyBody(values) });
      }
      onClose();
    } catch (err: unknown) {
      if (!isEdit && isSdkError(err) && err.status === 409) {
        setError("data", { message: "This public key already exists." });
      } else {
        const invalidMessage = isEdit ? INVALID_PATTERN_MESSAGE : INVALID_KEY_OR_PATTERN_MESSAGE;
        setError("root", {
          message:
            isSdkError(err) && err.status === 400
              ? invalidMessage
              : `Failed to ${isEdit ? "update" : "create"} public key`,
        });
      }
    }
  };

  return (
    <FormModal
      size="lg"
      form={form}
      onSubmit={onSubmit}
      open={open}
      onClose={onClose}
      icon={<KeyIcon />}
      title={isEdit ? "Edit public key" : "New public key"}
      description="Whoever holds the matching private key can connect to the devices, and as the users, you allow here."
      submitLabel={isEdit ? "Save changes" : "Create key"}
    >
      <FormInputField
        name="name"
        control={control}
        id="public-key-name"
        label="Name"
        placeholder="Name used to identify the public key"
      />

      <div>
        <FormRadioGroupField<KeyFormValues>
          name="usernameOption"
          control={control}
          label="Username access"
        >
          <RadioCard
            value="all"
            icon={<UserGroupIcon className="w-4 h-4" />}
            label="Allow any user"
            description="The key will work for all usernames on the device."
          />
          <RadioCard
            value="username"
            icon={<UserIcon className="w-4 h-4" />}
            label="Restrict by username"
            description="Only allow connections matching a username pattern."
          />
        </FormRadioGroupField>
        {usernameOption === "username" && (
          <div className="mt-2">
            <FormInputField
              name="username"
              control={control}
              id="public-key-username-pattern"
              label="Username pattern"
              hideLabel
              placeholder="e.g. root"
              variant="mono"
            />
          </div>
        )}
      </div>

      <div>
        <FormRadioGroupField<KeyFormValues>
          name="filterOption"
          control={control}
          label="Device access"
        >
          <RadioCard
            value="all"
            icon={<DevicesIcon className="w-4 h-4" />}
            label="All devices"
            description="The key will be accepted by any device in the namespace."
          />
          <RadioCard
            value="hostname"
            icon={<ClipboardDocumentListIcon className="w-4 h-4" />}
            label="Filter by hostname"
            description="Restrict access to devices whose whole name the pattern matches."
          />
          <RadioCard
            value="tags"
            icon={<TagIcon className="w-4 h-4" />}
            label="Filter by tags"
            description="Restrict access to devices matching specific tags."
          />
        </FormRadioGroupField>
        {filterOption === "hostname" && (
          <div className="mt-2">
            <FormInputField
              name="hostname"
              control={control}
              id="public-key-hostname-pattern"
              label="Hostname pattern"
              hideLabel
              placeholder="e.g. .*"
              variant="mono"
            />
          </div>
        )}
        {filterOption === "tags" && (
          <div className="mt-2">
            <FormTagsSelector
              name="tags"
              control={control}
              id="public-key-filter-tags"
              label="Filter by tags"
              withValues
              hint="A device carrying any of these tags matches. Give a tag a value to match only devices holding it."
            />
          </div>
        )}
      </div>

      <KeyDataInput
        name="data"
        control={control}
        disabled={isEdit}
        onFileName={handleFileName}
      />
    </FormModal>
  );
}

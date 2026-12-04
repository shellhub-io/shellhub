import { useMutation } from "@tanstack/react-query";
import { PlusIcon, UserPlusIcon } from "@heroicons/react/24/outline";
import { isSdkError } from "@/api/errors";
import FormModal from "@/components/common/FormModal";
import { useDrawerForm } from "@/hooks/useDrawerForm";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { createUserAdminMutation } from "@/client";
import UserFormFields from "./UserFormFields";
import {
  userSchema,
  buildUserDefaults,
  buildUserPayload,
  type UserFormValues,
} from "./userSchema";

interface CreateUserModalProps {
  open: boolean;
  onClose: () => void;
}

/**
 * Creates a user as an admin. The account is created already confirmed, since an admin creating
 * it is the confirmation.
 */
export default function CreateUserModal({
  open,
  onClose,
}: CreateUserModalProps) {
  const invalidateUsers = useInvalidateByIds("getUsers", "getStats");
  const createUser = useMutation({
    ...createUserAdminMutation(),
    onSuccess: invalidateUsers,
  });

  const schema = userSchema("create");
  const defaults = buildUserDefaults();

  const form = useDrawerForm(open, schema, defaults);
  const { control, setError, clearErrors } = form;

  const onValid = async (values: UserFormValues) => {
    clearErrors("root");
    try {
      await createUser.mutateAsync({
        body: buildUserPayload("create", values),
      });
      onClose();
    } catch (err) {
      const message =
        isSdkError(err) && err.status === 409
          ? "A user with this email or username already exists."
          : "Failed to create user. Please try again.";

      setError("root", { message });
    }
  };

  return (
    <FormModal
      form={form}
      onSubmit={onValid}
      open={open}
      onClose={onClose}
      icon={<UserPlusIcon />}
      title="Create user"
      description="Add an account that signs in with a username and password."
      submitLabel="Create User"
      submitIcon={<PlusIcon className="w-4 h-4" strokeWidth={2} />}
    >
      <UserFormFields control={control} mode="create" idPrefix="create-user" />
    </FormModal>
  );
}

import { TrashIcon } from "@heroicons/react/24/outline";
import ObjectName from "@/components/common/ObjectName";
import UserDeletionDialog from "./UserDeletionDialog";

interface DeleteUserDialogProps {
  open: boolean;
  onClose: () => void;
  user: { id: string; name: string } | null;
  onDeleted?: () => void;
}

/**
 * Confirms deleting a user, naming them so the wrong row cannot be confirmed by habit.
 */
export default function DeleteUserDialog({
  open,
  onClose,
  user,
  onDeleted,
}: DeleteUserDialogProps) {
  return (
    <UserDeletionDialog
      open={open}
      onClose={onClose}
      userId={user?.id}
      onDeleted={onDeleted}
      icon={<TrashIcon />}
      title="Delete user"
      description={
        <>
          <ObjectName>{user?.name}</ObjectName> is removed with all the
          namespace data they own. This can't be undone.
        </>
      }
      confirmLabel="Delete user"
      failureMessage="Failed to delete user. Please try again."
    />
  );
}

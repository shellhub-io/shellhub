import { NoSymbolIcon } from "@heroicons/react/24/outline";
import ObjectName from "@/components/common/ObjectName";
import UserDeletionDialog from "./UserDeletionDialog";

interface RejectAccountDialogProps {
  open: boolean;
  onClose: () => void;
  user: { id: string; email: string } | null;
}

/**
 * Confirms rejecting an account request, which deletes the pending account.
 */
export default function RejectAccountDialog({
  open,
  onClose,
  user,
}: RejectAccountDialogProps) {
  return (
    <UserDeletionDialog
      open={open}
      onClose={onClose}
      userId={user?.id}
      icon={<NoSymbolIcon />}
      title="Reject user"
      description={
        <>
          <ObjectName>{user?.email}</ObjectName> is removed and doesn&apos;t
          join the namespace that added them.
        </>
      }
      confirmLabel="Reject"
      failureMessage="Failed to reject the account. Please try again."
    />
  );
}

import { useState } from "react";
import type { ReactNode } from "react";
import { useMutation } from "@tanstack/react-query";
import { adminDeleteUserMutation } from "@/client";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import ConfirmDialog from "@/components/common/ConfirmDialog";

interface UserDeletionDialogProps {
  open: boolean;
  onClose: () => void;
  userId: string | undefined;
  onDeleted?: () => void;
  icon: ReactNode;
  title: string;
  description: ReactNode;
  confirmLabel: string;
  failureMessage: string;
}

/**
 * UserDeletionDialog confirms an admin deletion of a user, which also removes the namespaces they
 * own. On success it refreshes the user and namespace lists, the user's own query, the instance
 * counts and the namespace details that listed them as a member, waits for that refresh to finish,
 * then closes and calls onDeleted. On failure it stays open and shows failureMessage until the
 * next attempt or until it closes. When userId is undefined, confirming does nothing.
 */
export default function UserDeletionDialog({
  open,
  onClose,
  userId,
  onDeleted,
  icon,
  title,
  description,
  confirmLabel,
  failureMessage,
}: UserDeletionDialogProps) {
  const invalidate = useInvalidateByIds(
    "getUsers",
    "getUser",
    "getStats",
    "getNamespaceAdmin",
    "getNamespacesAdmin",
  );
  const deleteUser = useMutation({
    ...adminDeleteUserMutation(),
    onSuccess: invalidate,
  });
  const [error, setError] = useState("");

  return (
    <ConfirmDialog
      open={open}
      onClose={() => {
        setError("");
        onClose();
      }}
      onConfirm={async () => {
        if (userId === undefined) return;
        setError("");
        try {
          await deleteUser.mutateAsync({ path: { id: userId } });
          onClose();
          onDeleted?.();
        } catch {
          setError(failureMessage);
        }
      }}
      icon={icon}
      title={title}
      description={description}
      errorMessage={error || null}
      confirmLabel={confirmLabel}
    />
  );
}

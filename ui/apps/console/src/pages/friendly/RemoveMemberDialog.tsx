import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { apiErrorMessage } from "@/api/errors";
import { removeNamespaceMemberMutation, type MemberView } from "@/client";
import DepartingDevices from "@/components/common/DepartingDevices";
import AskDialog from "@/components/friendly/AskDialog";
import { useHasPermission } from "@/hooks/useHasPermission";
import {
  DEVICE_ROW_QUERIES,
  NAMESPACE_QUERIES,
  useInvalidateByIds,
} from "@/hooks/useInvalidateQueries";
import { useMemberDevices } from "@/hooks/useMemberDevices";

/**
 * Removes a member from the namespace, in the friendly interface, saying that the devices they
 * paired go with them unless kept as team devices, which the dialog offers to whoever may.
 */
export default function RemoveMemberDialog({
  tenantId,
  member,
  onClose,
}: {
  tenantId: string;
  member: MemberView;
  onClose: () => void;
}) {
  const { id = "" } = member;
  const name = member.name || member.email || "";
  const [keep, setKeep] = useState<string[]>([]);
  const [failure, setFailure] = useState<string | null>(null);
  const refresh = useInvalidateByIds(
    ...NAMESPACE_QUERIES,
    "listNamespaceMembers",
    ...DEVICE_ROW_QUERIES,
    "getStats",
  );
  const remove = useMutation({
    ...removeNamespaceMemberMutation(),
    onSuccess: refresh,
  });
  const devices = useMemberDevices(id);
  const canKeep = useHasPermission("ProvisioningKeyCreate");

  const go = async () => {
    setFailure(null);
    try {
      await remove.mutateAsync({
        path: { tenant: tenantId, uid: id },
        query: keep.length > 0 ? { keep_devices: keep } : undefined,
      });
      onClose();
    } catch (error) {
      setFailure(apiErrorMessage(error));
    }
  };

  return (
    <AskDialog
      title={`Remove ${name}?`}
      onClose={onClose}
      actions={
        <>
          <button
            type="button"
            className="friendly-button"
            disabled={remove.isPending}
            onClick={onClose}
          >
            Not now
          </button>
          <button
            type="button"
            className="friendly-button"
            data-tone="bad"
            disabled={remove.isPending || devices.isLoading || devices.isError}
            onClick={() => void go()}
          >
            Remove
          </button>
        </>
      }
    >
      <p>
        They lose access to this namespace, its devices and its sessions.
        Someone has to invite them again to bring them back.
      </p>
      <div className="mt-5 empty:hidden">
        <DepartingDevices
          memberId={id}
          keep={keep}
          onKeepChange={canKeep ? setKeep : undefined}
        />
      </div>
      {failure && (
        <p role="alert" className="mt-3 text-sm text-accent-red">
          {failure}
        </p>
      )}
    </AskDialog>
  );
}

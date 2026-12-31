import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { apiErrorMessage } from "@/api/errors";
import { updateNamespaceMemberMutation, type MemberView } from "@/client";
import DepartingDevices from "@/components/common/DepartingDevices";
import AskDialog from "@/components/friendly/AskDialog";
import RolePicker from "@/components/friendly/RolePicker";
import { useHasPermission } from "@/hooks/useHasPermission";
import {
  DEVICE_ROW_QUERIES,
  NAMESPACE_QUERIES,
  useInvalidateByIds,
} from "@/hooks/useInvalidateQueries";
import { useMemberDevices } from "@/hooks/useMemberDevices";
import { assignableRoleOr, type AssignableRole } from "@/pages/team/helpers";
import { hasPermission } from "@/utils/permission";

/**
 * Changes what a member is in the namespace, in the friendly interface. A role that can no longer
 * accept devices takes the devices the member paired with it, unless each is kept as a team device,
 * which the dialog offers to whoever may.
 */
export default function ChangeRoleDialog({
  tenantId,
  member,
  onClose,
}: {
  tenantId: string;
  member: MemberView;
  onClose: () => void;
}) {
  const { id = "", role: current = "observer" } = member;
  const name = member.name || member.email || "";
  const [role, setRole] = useState(assignableRoleOr(current, "operator"));
  const [keep, setKeep] = useState<string[]>([]);
  const [failure, setFailure] = useState<string | null>(null);
  const refresh = useInvalidateByIds(
    ...NAMESPACE_QUERIES,
    "listNamespaceMembers",
    ...DEVICE_ROW_QUERIES,
    "getStats",
  );
  const update = useMutation({
    ...updateNamespaceMemberMutation(),
    onSuccess: refresh,
  });
  const canKeep = useHasPermission("ProvisioningKeyCreate");
  const devicesLeave = !hasPermission(role, "DeviceStatusUpdate");
  const devices = useMemberDevices(id, devicesLeave);
  const unchanged = role === current;

  const save = async () => {
    setFailure(null);
    try {
      await update.mutateAsync({
        path: { tenant: tenantId, uid: id },
        body:
          devicesLeave && keep.length > 0
            ? { role, keep_devices: keep }
            : { role },
      });
      onClose();
    } catch (error) {
      setFailure(apiErrorMessage(error));
    }
  };

  return (
    <AskDialog
      title={`What is ${name} here?`}
      onClose={onClose}
      actions={
        <>
          <button
            type="button"
            className="friendly-button"
            disabled={update.isPending}
            onClick={onClose}
          >
            Not now
          </button>
          <button
            type="button"
            className="friendly-button"
            data-tone="go"
            disabled={
              unchanged ||
              update.isPending ||
              (devicesLeave && (devices.isLoading || devices.isError))
            }
            onClick={() => void save()}
          >
            Save
          </button>
        </>
      }
    >
      <RolePicker
        value={role}
        onChange={(next: AssignableRole) => {
          setRole(next);
          setKeep([]);
        }}
      />
      {devicesLeave && (
        <div className="mt-5">
          <DepartingDevices
            memberId={id}
            keep={keep}
            onKeepChange={canKeep ? setKeep : undefined}
          />
        </div>
      )}
      {failure && (
        <p role="alert" className="mt-3 text-sm text-accent-red">
          {failure}
        </p>
      )}
    </AskDialog>
  );
}

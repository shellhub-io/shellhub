import { PencilSquareIcon, UserCircleIcon } from "@heroicons/react/24/outline";
import { IconButton } from "@shellhub/design-system/primitives";
import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { apiErrorMessage } from "@/api/errors";
import { updateNamespaceMemberMutation } from "@/client";
import ContextualDialog from "@/components/common/ContextualDialog";
import DepartingDevices from "@/components/common/DepartingDevices";
import ObjectName from "@/components/common/ObjectName";
import { useHasPermission } from "@/hooks/useHasPermission";
import {
  useInvalidateByIds,
  NAMESPACE_QUERIES,
  DEVICE_ROW_QUERIES,
} from "@/hooks/useInvalidateQueries";
import { useMemberDevices } from "@/hooks/useMemberDevices";
import { hasPermission } from "@/utils/permission";
import { RoleSelector } from "./constants";
import { assignableRoleOr, type AssignableRole } from "./helpers";

/**
 * Changes a member's role from their row, anchored to the edit button. Saving the role the member
 * already has is not offered, and a role that can't be assigned (an owner's) starts at operator.
 */
export default function MemberRoleDialog({
  tenantId,
  memberId,
  email,
  role,
}: {
  tenantId: string;
  memberId: string;
  email: string;
  role: string;
}) {
  const current = assignableRoleOr(role, "operator");
  const [next, setNext] = useState<AssignableRole>(current);
  const [keepDevices, setKeepDevices] = useState<string[]>([]);
  const invalidateMembership = useInvalidateByIds(
    ...NAMESPACE_QUERIES,
    "listNamespaceMembers",
    ...DEVICE_ROW_QUERIES,
    "getStats",
  );
  const updateRole = useMutation({
    ...updateNamespaceMemberMutation(),
    onSuccess: invalidateMembership,
  });
  const canKeepDevices = useHasPermission("ProvisioningKeyCreate");
  const devicesLeave = !hasPermission(next, "DeviceStatusUpdate");
  const devices = useMemberDevices(memberId, devicesLeave);

  return (
    <ContextualDialog
      width="md"
      trigger={
        <IconButton variant="primary" title="Edit role" aria-label="Edit role">
          <PencilSquareIcon className="w-4 h-4" />
        </IconButton>
      }
      onOpenChange={(open) => {
        if (open) {
          setNext(current);
          setKeepDevices([]);
        }
      }}
      icon={<UserCircleIcon />}
      title="Edit role"
      description={
        <>
          What <ObjectName>{email}</ObjectName> can do in this namespace.
        </>
      }
      submitLabel="Save role"
      submitDisabled={
        next === current ||
        (devicesLeave && (devices.isLoading || devices.isError))
      }
      onSubmit={async () => {
        try {
          await updateRole.mutateAsync({
            path: { tenant: tenantId, uid: memberId },
            body:
              devicesLeave && keepDevices.length > 0
                ? { role: next, keep_devices: keepDevices }
                : { role: next },
          });
        } catch (err) {
          throw new Error(apiErrorMessage(err), { cause: err });
        }
      }}
    >
      <RoleSelector value={next} onChange={setNext} />
      {devicesLeave && (
        <DepartingDevices
          memberId={memberId}
          keep={keepDevices}
          onKeepChange={canKeepDevices ? setKeepDevices : undefined}
        />
      )}
    </ContextualDialog>
  );
}

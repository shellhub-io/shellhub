import { useState } from "react";
import { apiErrorMessage } from "@/api/errors";
import DepartingDevices from "@/components/common/DepartingDevices";
import AskDialog from "@/components/friendly/AskDialog";
import { useMemberDevices } from "@/hooks/useMemberDevices";
import {
  useCurrentNamespace,
  useLeaveNamespace,
} from "@/hooks/useNamespaceRequests";

/**
 * Takes the signed-in user out of the namespace, saying that the devices they paired go with them.
 * The user is sent on to where they land without it; a refusal keeps the dialog open.
 */
export default function LeaveDialog({
  tenantId,
  userId,
  onClose,
}: {
  tenantId: string;
  userId: string;
  onClose: () => void;
}) {
  const { namespace } = useCurrentNamespace();
  const leave = useLeaveNamespace();
  const devices = useMemberDevices(userId);
  const [failure, setFailure] = useState<string | null>(null);

  const go = async () => {
    setFailure(null);
    try {
      await leave.mutateAsync(tenantId);
    } catch (error) {
      setFailure(apiErrorMessage(error));
    }
  };

  return (
    <AskDialog
      title={`Leave ${namespace?.name ?? "this namespace"}?`}
      onClose={onClose}
      actions={
        <>
          <button
            type="button"
            className="friendly-button"
            disabled={leave.isPending}
            onClick={onClose}
          >
            Not now
          </button>
          <button
            type="button"
            className="friendly-button"
            data-tone="bad"
            disabled={leave.isPending || devices.isLoading || devices.isError}
            onClick={() => void go()}
          >
            Leave
          </button>
        </>
      }
    >
      <p>
        You lose access to its devices and sessions. To come back, someone has
        to invite you again.
      </p>
      <div className="mt-5 empty:hidden">
        <DepartingDevices memberId={userId} self />
      </div>
      {failure && (
        <p role="alert" className="mt-3 text-sm text-accent-red">
          {failure}
        </p>
      )}
    </AskDialog>
  );
}

import { Fragment } from "react";
import { Button } from "@shellhub/design-system/primitives";
import RestrictedAction from "@/components/common/RestrictedAction";
import type { EntityOperation } from "@/hooks/useActionDialog";

interface StatusDecisionActionsProps {
  status: string | undefined;
  onRequest: (operation: EntityOperation) => void;
}

/**
 * StatusDecisionActions renders the accept, reject and remove buttons a pending or rejected device
 * or container offers on its details page, and nothing for any other status. Each status mounts
 * its own buttons, so a status change never moves focus onto a different action.
 */
export default function StatusDecisionActions({
  status,
  onRequest,
}: StatusDecisionActionsProps) {
  if (status === "pending") {
    return (
      <Fragment key="pending">
        <RestrictedAction permission="DeviceStatusUpdate">
          <Button variant="success" onClick={() => onRequest("accept")}>
            Accept
          </Button>
        </RestrictedAction>
        <RestrictedAction permission="DeviceStatusUpdate">
          <Button variant="warning" onClick={() => onRequest("reject")}>
            Reject
          </Button>
        </RestrictedAction>
      </Fragment>
    );
  }

  if (status === "rejected") {
    return (
      <Fragment key="rejected">
        <RestrictedAction permission="DeviceStatusUpdate">
          <Button variant="success" onClick={() => onRequest("accept")}>
            Accept
          </Button>
        </RestrictedAction>
        <RestrictedAction permission="DeviceRemove">
          <Button variant="destructive" onClick={() => onRequest("remove")}>
            Remove
          </Button>
        </RestrictedAction>
      </Fragment>
    );
  }

  return null;
}

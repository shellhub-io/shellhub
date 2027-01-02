import { ServerStackIcon } from "@heroicons/react/24/outline";
import { Button } from "@shellhub/design-system/primitives";
import { Link } from "react-router-dom";
import Modal from "@/components/common/Modal";
import RestrictedAction from "@/components/common/RestrictedAction";

const CODE = "font-mono text-xs text-text-primary";

/**
 * How a device becomes a host. Nothing is registered here: the agent finds Docker by itself, so this
 * says what it takes and what to check when a device does not show up.
 */
export default function AddHostModal({ onClose }: { onClose: () => void }) {
  return (
    <Modal
      open
      onClose={onClose}
      icon={<ServerStackIcon />}
      title="Add a host"
      description="Any device that runs Docker shows up here on its own."
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Close
          </Button>
          <RestrictedAction permission="DeviceStatusUpdate">
            <Button as={Link} to="/devices/add">
              Add Device
            </Button>
          </RestrictedAction>
        </>
      }
    >
      <ol className="list-decimal space-y-2 pl-5 text-sm text-text-secondary">
        <li>Install Docker or Podman on the machine.</li>
        <li>Add the machine as a device, if it is not one yet.</li>
        <li>
          Its agent finds the engine when it connects, and checks again about
          every ten minutes.
        </li>
      </ol>
      <h3 className="mt-6 text-sm font-medium text-text-primary">
        If a device does not show up
      </h3>
      <ul className="mt-2 list-disc space-y-2 pl-5 text-sm text-text-secondary">
        <li>Update its agent. An older one does not report Docker.</li>
        <li>
          Check that <code className={CODE}>SHELLHUB_CONTAINERS</code> is not{" "}
          <code className={CODE}>false</code> in the agent&apos;s settings.
        </li>
      </ul>
    </Modal>
  );
}

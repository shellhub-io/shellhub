import { PlusIcon } from "@heroicons/react/24/outline";
import { Link } from "react-router-dom";
import PageHeader from "@/components/common/PageHeader";
import { useNamespaceLegacy } from "@/hooks/useNamespaceLegacy";
import PlaintextServerError from "@/pages/add-device/PlaintextServerError";
import AddDeviceSteps from "./AddDeviceSteps";

/**
 * Adding a device in the friendly interface, with the way to a provisioning key for many, which a
 * legacy namespace does not have.
 */
export default function AddDevice() {
  const legacy = useNamespaceLegacy() === true;

  return (
    <div className="pb-8">
      <PageHeader
        icon={<PlusIcon />}
        title="Add a device"
        description="Install the ShellHub agent on it. The agent connects it to this server, so you can access and manage it remotely."
      />
      <PlaintextServerError origin={window.location.origin} />
      <AddDeviceSteps />
      {!legacy && (
        <p className="text-text-secondary">
          Adding many, or nobody at the machine?{" "}
          <Link to="/devices/add/fleet" className="friendly-link">
            Use a provisioning key
          </Link>
        </p>
      )}
    </div>
  );
}

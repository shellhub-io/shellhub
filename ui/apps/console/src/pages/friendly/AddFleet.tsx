import { PlusIcon } from "@heroicons/react/24/outline";
import Breadcrumb from "@/components/common/Breadcrumb";
import PageHeader from "@/components/common/PageHeader";
import Fleet from "@/pages/add-device/Fleet";
import PlaintextServerError from "@/pages/add-device/PlaintextServerError";
import Arrivals from "./Arrivals";
import { useArrivals } from "./useArrivals";

/**
 * Adding many devices unattended, with a provisioning key. The ones that register while the page
 * is open are listed over the keys.
 */
export default function AddFleet() {
  const { joined, waiting } = useArrivals();

  return (
    <div className="pb-8">
      <Breadcrumb
        items={[
          { label: "Add a device", to: "/devices/add" },
          { label: "Many devices" },
        ]}
      />
      <PageHeader
        icon={<PlusIcon />}
        title="Add many devices"
        description="Each one that runs the command of a key joins with nobody at the machine."
      />
      <PlaintextServerError origin={window.location.origin} />
      <div aria-live="polite" className="mb-8 empty:hidden">
        <Arrivals joined={joined} waiting={waiting} />
      </div>
      <Fleet />
    </div>
  );
}

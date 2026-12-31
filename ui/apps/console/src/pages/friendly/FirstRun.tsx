import Face from "@/components/friendly/Face";
import PlaintextServerError from "@/pages/add-device/PlaintextServerError";
import { accountDisplayName, useAuthStore } from "@/stores/authStore";
import AddDeviceSteps from "./AddDeviceSteps";

/**
 * The home of an account that has a namespace and no device: the steps to add one, which it
 * shows on every visit until a device is in.
 */
export default function FirstRun() {
  const person = useAuthStore(accountDisplayName);

  return (
    <div className="pb-8">
      <div className="mb-9 flex items-center gap-3.5 sm:gap-5 sm:pt-4 max-sm:[&>svg]:h-auto max-sm:[&>svg]:w-16">
        <Face size={76} />
        <div className="min-w-0">
          <h1 className="break-words text-3xl font-semibold leading-tight text-text-primary sm:text-4xl">
            Welcome, <bdi>{person}</bdi>
          </h1>
          <p className="mt-1.5 text-lg text-text-secondary">
            Install the ShellHub agent on your first device. The agent connects
            it to this server, so you can access and manage it remotely.
          </p>
        </div>
      </div>

      <PlaintextServerError origin={window.location.origin} />
      <AddDeviceSteps />
    </div>
  );
}

import { CpuChipIcon } from "@heroicons/react/24/outline";
import { Link, useParams } from "react-router-dom";
import PageLoader from "@/components/common/PageLoader";
import ResourceNotFound from "@/components/common/ResourceNotFound";
import Fact from "@/components/friendly/Fact";
import MachinePage from "@/components/friendly/MachinePage";
import { useDeviceActionRunner } from "@/hooks/useDeviceActionRunner";
import {
  useAddDeviceTag,
  useDevice,
  useRemoveDeviceTag,
  useRenameDevice,
} from "@/hooks/useDeviceRequests";
import { useProvisioningKeys } from "@/hooks/useProvisioningKeyRequests";
import CustomFieldsSection from "@/pages/devices/CustomFieldsSection";
import PairedBy from "@/pages/devices/PairedBy";
import {
  enrollmentSourceName,
  provisioningKeyActivityPath,
  resolveEnrollmentSource,
} from "@/pages/provisioning-keys/helpers";
import { useAuthStore } from "@/stores/authStore";

/**
 * One device in the friendly interface, with how it joined the namespace and its custom fields.
 */
export default function Device() {
  const { uid } = useParams<{ uid: string }>();
  const { device, isLoading, error } = useDevice(uid ?? "");
  const tenant = useAuthStore((s) => s.tenant) ?? "";
  const { provisioningKeys } = useProvisioningKeys();
  const rename = useRenameDevice();
  const addTag = useAddDeviceTag();
  const removeTag = useRemoveDeviceTag();
  const runAction = useDeviceActionRunner();

  if (isLoading) return <PageLoader label="Loading device" />;
  if (error || !device)
    return (
      <ResourceNotFound
        icon={CpuChipIcon}
        resource="Device"
        backTo="/devices"
      />
    );

  const enrollment = resolveEnrollmentSource(
    device.provisioning_key_id,
    provisioningKeys,
  );

  return (
    <MachinePage
      kind="device"
      machine={device}
      back={{ to: "/devices", label: "Devices" }}
      rename={rename.mutateAsync}
      addTag={addTag.mutateAsync}
      removeTag={removeTag.mutateAsync}
      runAction={runAction}
      facts={
        <>
          {enrollment && device.provisioning_key_id && (
            <Fact label="Joined through">
              <Link
                to={provisioningKeyActivityPath(device.provisioning_key_id)}
                className="friendly-link"
              >
                {enrollmentSourceName(enrollment)}
              </Link>
            </Fact>
          )}
          {device.owner_id && (
            <Fact label="Paired by">
              <PairedBy
                tenantId={tenant}
                uid={device.uid}
                name={device.name}
                ownerId={device.owner_id}
              />
            </Fact>
          )}
        </>
      }
    >
      <div className="rounded-xl bg-card p-5">
        <CustomFieldsSection
          uid={device.uid}
          customFields={device.custom_fields ?? {}}
        />
      </div>
    </MachinePage>
  );
}

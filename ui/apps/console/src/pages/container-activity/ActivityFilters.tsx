import {
  CpuChipIcon,
  UserIcon,
  WrenchScrewdriverIcon,
} from "@heroicons/react/24/outline";
import { useState } from "react";
import PickFilter from "@/components/common/fields/PickFilter";
import { useApiKeys } from "@/hooks/useApiKeyRequests";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { useDevices } from "@/hooks/useDevices";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { OPERATIONS } from "../container-policies/containerPolicySchema";

const OPTIONS = [{ value: "view", label: "View" }, ...OPERATIONS];

/**
 * The filters of the activity list that name a person, a device or an operation. Any member or API
 * key can be picked, and any device the search finds, whether or not it did anything.
 */
export default function ActivityFilters({
  principal,
  device,
  operation,
  onPrincipalChange,
  onDeviceChange,
  onOperationChange,
}: {
  principal: string;
  device: string;
  operation: string;
  onPrincipalChange: (id: string) => void;
  onDeviceChange: (uid: string) => void;
  onOperationChange: (operation: string) => void;
}) {
  const { namespace } = useCurrentNamespace();
  const apiKeys = useApiKeys();
  const people = [
    ...(namespace?.members ?? []).map((m) => ({ value: m.id, label: m.email })),
    ...apiKeys.map((k) => ({ value: k.id, label: k.name })),
  ].filter(
    (p): p is { value: string; label: string } => !!p.value && !!p.label,
  );

  const [search, setSearch] = useState("");
  const [pickedDevice, setPickedDevice] = useState("");
  const { devices } = useDevices({
    status: "accepted",
    search: useDebouncedValue(search),
    keepPreviousPage: true,
  });
  const deviceOptions = devices.map((d) => ({ value: d.uid, label: d.name }));

  const labelOf = (options: { value: string; label: string }[], id: string) =>
    options.find((o) => o.value === id)?.label;

  return (
    <>
      <PickFilter
        icon={<UserIcon strokeWidth={2} />}
        label="Who"
        anyLabel="Anyone"
        value={principal}
        selectedLabel={labelOf(people, principal) ?? principal.slice(0, 12)}
        options={people}
        onChange={onPrincipalChange}
      />
      <PickFilter
        icon={<CpuChipIcon strokeWidth={2} />}
        label="Device"
        anyLabel="Any device"
        value={device}
        selectedLabel={
          labelOf(deviceOptions, device) || pickedDevice || device.slice(0, 12)
        }
        options={deviceOptions}
        onSearch={setSearch}
        onChange={(uid) => {
          setPickedDevice(labelOf(deviceOptions, uid) ?? "");
          onDeviceChange(uid);
        }}
      />
      <PickFilter
        icon={<WrenchScrewdriverIcon strokeWidth={2} />}
        label="Operation"
        anyLabel="Any operation"
        value={operation}
        selectedLabel={labelOf(OPTIONS, operation)}
        options={OPTIONS}
        onChange={onOperationChange}
      />
    </>
  );
}

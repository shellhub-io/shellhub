import type { Device } from "@/client";

type DeviceFacts = Pick<
  Device,
  "info" | "status" | "ephemeral" | "provisioning_key_id" | "owner_id"
>;

const systemTagValues = {
  "shellhub.io/os": (device) => device.info?.id,
  "shellhub.io/os-version": (device) => device.info?.os_version,
  "shellhub.io/arch": (device) => device.info?.arch,
  "shellhub.io/platform": (device) => device.info?.platform,
  "shellhub.io/agent-version": (device) => device.info?.version,
  "shellhub.io/status": (device) => device.status,
  "shellhub.io/ephemeral": (device) =>
    device.ephemeral === undefined ? undefined : String(device.ephemeral),
  "shellhub.io/provisioning-key": (device) => device.provisioning_key_id,
  "shellhub.io/owner": (device) => device.owner_id,
} satisfies Record<string, (device: DeviceFacts) => string | undefined>;

/** The name of a tag ShellHub owns, whose value on a device is a fact ShellHub knows about it. */
export type SystemTag = keyof typeof systemTagValues;

/** Every system tag, in the order the server lists them. */
export const SYSTEM_TAGS = Object.keys(systemTagValues) as SystemTag[];

/** The prefix of every tag holding a label a device reports about itself, such as device.shellhub.io/serial. */
export const DEVICE_LABEL_PREFIX = "device.shellhub.io/";

/** The tooltip that explains why a label a device reports has no remove button or value editing. */
export const DEVICE_LABEL_HINT =
  "Reported by the device. Only its agent can change it.";

/** Whether name is a label a device reports, which only the device's agent can set or clear. */
export function isDeviceLabelTag(name: string): boolean {
  return (
    name.startsWith(DEVICE_LABEL_PREFIX) &&
    name.length > DEVICE_LABEL_PREFIX.length
  );
}

/** Whether name is one of SYSTEM_TAGS. */
export function isSystemTag(name: string): name is SystemTag {
  return Object.hasOwn(systemTagValues, name);
}

const systemTagNames: Record<SystemTag, string> = {
  "shellhub.io/os": "OS",
  "shellhub.io/os-version": "OS version",
  "shellhub.io/arch": "Architecture",
  "shellhub.io/platform": "Platform",
  "shellhub.io/agent-version": "Agent version",
  "shellhub.io/status": "Status",
  "shellhub.io/ephemeral": "Ephemeral",
  "shellhub.io/provisioning-key": "Provisioning key",
  "shellhub.io/owner": "Owner",
};

/** The name the console shows for a tag: a readable one for a system tag, the name itself otherwise. */
export function tagDisplayName(name: string): string {
  return isSystemTag(name) ? systemTagNames[name] : name;
}

/**
 * The value the system tag holds on device, read from the field the server takes it from, or
 * undefined when the device has none, as for an OS version an older agent does not report.
 */
export function systemTagValue(
  device: DeviceFacts,
  tag: SystemTag,
): string | undefined {
  const value = systemTagValues[tag](device);
  return value === "" ? undefined : value;
}

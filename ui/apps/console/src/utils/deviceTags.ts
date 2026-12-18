import type { Device } from "@/client";

/**
 * A device whose tags are flattened to plain names, the shape the console renders. tagValues holds
 * the value of each tag that has one on the device, keyed by tag name, in an object without a
 * prototype so a tag named __proto__ or constructor is a key like any other; read it with
 * Object.hasOwn.
 */
export type TaggedDevice = Omit<Device, "tags"> & {
  tags: string[];
  tagValues: Record<string, string>;
};

/**
 * Normalizes a device's tags to plain strings and collects the values its tags hold. The API has
 * returned tags both as objects and as bare strings across versions, and a missing field as well,
 * so every caller downstream would otherwise repeat the same three-way check.
 */
export function normalizeDeviceTags(device: Device): TaggedDevice {
  const raw: unknown[] = Array.isArray(device.tags) ? device.tags : [];
  const tags: string[] = [];
  const tagValues = Object.create(null) as Record<string, string>;

  for (const t of raw) {
    if (typeof t === "object" && t !== null && "name" in t) {
      const tag = t as { name: string; value?: string | null };
      tags.push(tag.name);
      if (typeof tag.value === "string") tagValues[tag.name] = tag.value;
    } else {
      tags.push(String(t));
    }
  }

  return { ...device, tags, tagValues };
}

/**
 * The field that filters or sorts a device list by the tag named name, as the API spells it:
 * tag:<name>. The prefix keeps a tag called name or value apart from the tags.name and tags.value
 * fields.
 */
export function tagField(name: string): `tag:${string}` {
  return `tag:${name}`;
}

/**
 * The tag name a field written by tagField names, or null when field is not `tag:<name>` with a
 * name, so a column key from a link anyone can write is never taken for a tag by mistake.
 */
export function tagOfField(field: string): string | null {
  const prefix = tagField("");
  if (!field.startsWith(prefix) || field.length === prefix.length) return null;

  return field.slice(prefix.length);
}

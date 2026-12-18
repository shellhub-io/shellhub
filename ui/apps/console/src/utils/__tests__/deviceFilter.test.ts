import { describe, it, expect } from "vitest";
import { z } from "zod";
import {
  addDeviceFilterIssues,
  buildDeviceFilter,
  deviceFilterFields,
  type DeviceFilterValues,
} from "../deviceFilter";

const schema = z.object(deviceFilterFields).superRefine(addDeviceFilterIssues);

function issuesFor(values: DeviceFilterValues) {
  const result = schema.safeParse(values);
  if (result.success) return [];
  return result.error.issues.map((issue) => ({
    path: issue.path.join("."),
    message: issue.message,
  }));
}

describe("addDeviceFilterIssues", () => {
  it.each<[string, DeviceFilterValues]>([
    ["all devices", { filterOption: "all", hostname: "", tags: [] }],
    [
      "a hostname pattern",
      { filterOption: "hostname", hostname: "web-.*", tags: [] },
    ],
    ["one tag", { filterOption: "tags", hostname: "", tags: ["prod"] }],
    [
      "three tags",
      { filterOption: "tags", hostname: "", tags: ["a", "b", "c"] },
    ],
  ])("accepts %s", (_, values) => {
    expect(issuesFor(values)).toEqual([]);
  });

  it("reports an empty hostname on the hostname path", () => {
    const issues = issuesFor({
      filterOption: "hostname",
      hostname: "",
      tags: [],
    });
    expect(issues.map((issue) => issue.path)).toEqual(["hostname"]);
  });

  it.each<[string, string[], string]>([
    ["no tags", [], "Select at least one tag"],
    ["17 tags", Array.from({ length: 17 }, (_, i) => `t${i}`), "You can select up to 16 tags"],
  ])("reports %s on the tags path", (_, tags, message) => {
    expect(issuesFor({ filterOption: "tags", hostname: "", tags })).toEqual([
      { path: "tags", message },
    ]);
  });
});

describe("buildDeviceFilter", () => {
  it.each<[string, DeviceFilterValues, ReturnType<typeof buildDeviceFilter>]>([
    [
      "all devices as any hostname",
      { filterOption: "all", hostname: "x", tags: ["t"] },
      { hostname: ".*" },
    ],
    [
      "the trimmed hostname",
      { filterOption: "hostname", hostname: " web ", tags: ["t"] },
      { hostname: "web" },
    ],
    [
      "only the tags",
      { filterOption: "tags", hostname: "web", tags: ["t"] },
      { tags: ["t"] },
    ],
  ])("sends %s", (_, values, expected) => {
    expect(buildDeviceFilter(values)).toEqual(expected);
  });
});

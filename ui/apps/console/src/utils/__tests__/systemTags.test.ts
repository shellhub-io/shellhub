import { describe, expect, it } from "vitest";
import { mockDevice } from "@/tests/factories";
import { isSystemTag, systemTagValue } from "@/utils/systemTags";

describe("systemTagValue", () => {
  const device = mockDevice({
    status: "pending",
    ephemeral: false,
    owner_id: "user-1",
    provisioning_key_id: "digest-1",
    info: {
      id: "poky",
      pretty_name: "Poky 5.0.1",
      arch: "aarch64",
      platform: "native",
      version: "v0.22.0",
      os_version: "5.0.1+snapshot-20241112",
    },
  });

  it.each([
    { tag: "shellhub.io/os", value: "poky" },
    { tag: "shellhub.io/os-version", value: "5.0.1+snapshot-20241112" },
    { tag: "shellhub.io/arch", value: "aarch64" },
    { tag: "shellhub.io/platform", value: "native" },
    { tag: "shellhub.io/agent-version", value: "v0.22.0" },
    { tag: "shellhub.io/status", value: "pending" },
    { tag: "shellhub.io/ephemeral", value: "false" },
    { tag: "shellhub.io/provisioning-key", value: "digest-1" },
    { tag: "shellhub.io/owner", value: "user-1" },
  ] as const)("reads $tag from the device", ({ tag, value }) => {
    expect(systemTagValue(device, tag)).toBe(value);
  });

  it("has no OS version for an agent that does not report one", () => {
    expect(
      systemTagValue(mockDevice(), "shellhub.io/os-version"),
    ).toBeUndefined();
  });

  it("has no owner for a team device", () => {
    expect(
      systemTagValue(mockDevice({ owner_id: "" }), "shellhub.io/owner"),
    ).toBeUndefined();
  });
});

describe("isSystemTag", () => {
  it.each(["shellhub.io/os", "shellhub.io/owner"])("accepts %s", (name) => {
    expect(isSystemTag(name)).toBe(true);
  });

  it.each(["os", "shellhub.io/serial", "constructor"])(
    "refuses %s",
    (name) => {
      expect(isSystemTag(name)).toBe(false);
    },
  );
});

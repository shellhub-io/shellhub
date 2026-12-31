import { describe, it, expect, vi, beforeEach } from "vitest";
import { setEdition } from "@/tests/edition";
import { getAcceptErrorMessage, replacementToConfirm } from "../acceptErrors";

const REPLACE_UNCONFIRMED =
  "accepting the device replaces an offline device with the same identity and deletes its record";

const msg = (
  err: unknown,
  hasSubscription = false,
  canSubscribe = true,
  entityType?: "device" | "container",
) => getAcceptErrorMessage(err, hasSubscription, canSubscribe, entityType);

describe("getAcceptErrorMessage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    setEdition("community");
  });

  describe("402 Payment Required", () => {
    it("returns license copy for enterprise (non-cloud) on 402", () => {
      setEdition("enterprise");
      expect(msg({ status: 402 })).toMatch(/license/i);
    });

    it("separates a subscription block from a device-limit hit on cloud 402", () => {
      setEdition("cloud");

      const limitMsg = msg({ status: 402 });
      const subscriptionMsg = msg({ status: 402 }, true);

      expect(subscriptionMsg).not.toBe(limitMsg);
      expect(limitMsg).toMatch(/device limit/i);
      expect(subscriptionMsg).not.toMatch(/device limit/i);
    });

    it("returns generic fallback for community on 402 (not billing copy)", () => {
      expect(msg({ status: 402 })).not.toMatch(/billing|subscription|plan/i);
    });
  });

  describe("403 Forbidden", () => {
    it("returns namespace copy even when enterprise is true (403 ignores enterprise flag)", () => {
      setEdition("enterprise");
      expect(msg({ status: 403 })).toMatch(/namespace|permission/i);
    });

    it("names the device limit when the namespace is at the limit set on it", () => {
      const result = msg({
        status: 403,
        message: "maximum number of accepted devices reached",
      });

      expect(result).toMatch(/reached its device limit/i);
      expect(result).toMatch(
        /remove a device or ask the instance administrator/i,
      );
      expect(result).not.toMatch(/permission/i);
    });

    it("names the provisioning key's limit instead of a missing permission", () => {
      const result = msg({
        status: 403,
        message: "provisioning key usage limit reached",
      });

      expect(result).toMatch(/provisioning key .* reached its usage limit/i);
      expect(result).not.toMatch(/permission/i);
    });

    it("explains a refused replacement of an offline device", () => {
      expect(
        msg({
          status: 403,
          message:
            "accepting the device replaces an offline device with the same identity, which needs permission to remove devices",
        }),
      ).toMatch(
        /replaces an offline device with the same identity or device key.*allowed to remove devices/i,
      );
    });

    it("keeps the permission copy for any other 403 message", () => {
      expect(msg({ status: 403, message: "forbidden" })).toMatch(/permission/i);
    });
  });

  describe("409 Conflict", () => {
    it("returns rename copy for 409", () => {
      expect(msg({ status: 409 })).toMatch(/rename|name|already exists/i);
    });

    it("tells the user to stop the connected agent when the conflict is the MAC address", () => {
      const result = msg({
        status: 409,
        fields: { "identity.mac": "duplicated" },
      });

      expect(result).toMatch(/same MAC address is connected/i);
      expect(result).not.toMatch(/rename/i);
    });

    it("tells the user to stop the connected agent when the conflict is the device key", () => {
      const result = msg({ status: 409, fields: { public_key: "duplicated" } });

      expect(result).toMatch(/same device key is connected/i);
      expect(result).not.toMatch(/rename/i);
    });

    it("names the device an unconfirmed replacement would replace", () => {
      const result = msg({
        status: 409,
        message: REPLACE_UNCONFIRMED,
        fields: { replace: "field-box" },
      });

      expect(result).toMatch(/replaces field-box/);
      expect(result).not.toMatch(/rename/i);
    });

    it("asks to rename a device named replace whose name is taken", () => {
      const duplicatedName = {
        status: 409,
        message: "device duplicated",
        fields: { replace: "duplicated" },
      };

      expect(msg(duplicatedName)).toMatch(/rename/i);
      expect(replacementToConfirm(duplicatedName)).toBe("");
    });

    it("still asks to rename when the duplicated name happens to be mac", () => {
      expect(msg({ status: 409, fields: { mac: "duplicated" } })).toMatch(
        /rename/i,
      );
    });
  });

  describe("unknown errors", () => {
    it("returns a generic fallback for an unrecognized status code", () => {
      expect(msg({ status: 500 })).toMatch(
        /error occurred while accepting the device/i,
      );
    });

    it("returns a generic fallback for a non-sdk error object", () => {
      expect(msg(new Error("network failure"))).toMatch(
        /error occurred while accepting the device/i,
      );
    });
  });

  describe("entityType parameter", () => {
    it("interpolates 'container' into enterprise 402 copy", () => {
      setEdition("enterprise");
      const result = msg({ status: 402 }, false, true, "container");
      expect(result).toMatch(/container limit/i);
      expect(result).not.toMatch(/device/i);
    });

    it("interpolates 'container' into cloud 402 billing copy", () => {
      setEdition("cloud");
      const result = msg({ status: 402 }, false, true, "container");
      expect(result).toMatch(/container limit/i);
      expect(result).not.toMatch(/device/i);
    });

    it("interpolates 'container' into 403 copy", () => {
      const result = msg({ status: 403 }, false, true, "container");
      expect(result).toMatch(/containers/i);
      expect(result).not.toMatch(/device/i);
    });

    it("interpolates 'container' into the 403 device-limit copy", () => {
      const result = msg(
        { status: 403, message: "maximum number of accepted devices reached" },
        false,
        true,
        "container",
      );
      expect(result).toMatch(/container limit/i);
      expect(result).not.toMatch(/device/i);
    });

    it("interpolates 'container' into 409 copy", () => {
      const result = msg({ status: 409 }, false, true, "container");
      expect(result).toMatch(/container/i);
      expect(result).not.toMatch(/device/i);
    });

    it("interpolates 'container' into fallback copy", () => {
      const result = msg(new Error("boom"), false, true, "container");
      expect(result).toMatch(/container/i);
      expect(result).not.toMatch(/device/i);
    });
  });

  describe("canSubscribe parameter", () => {
    it("returns owner billing copy when canSubscribe is true on cloud 402", () => {
      setEdition("cloud");
      expect(msg({ status: 402 })).toMatch(/update your billing plan/i);
    });

    it("returns non-owner billing copy when canSubscribe is false on cloud 402", () => {
      setEdition("cloud");
      expect(msg({ status: 402 }, false, false)).toMatch(
        /ask the namespace owner/i,
      );
    });

    it("returns owner subscription copy when canSubscribe is true on cloud subscription-blocked 402", () => {
      setEdition("cloud");
      expect(msg({ status: 402 }, true, true)).toMatch(/open billing/i);
    });

    it("returns non-owner subscription copy when canSubscribe is false on cloud subscription-blocked 402", () => {
      setEdition("cloud");
      expect(msg({ status: 402 }, true, false)).toMatch(
        /ask the namespace owner/i,
      );
    });
  });
});

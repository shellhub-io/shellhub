import { describe, it, expect } from "vitest";
import { renderHook, waitFor } from "@testing-library/react";
import { http } from "msw";
import { buildFilter, useDevices } from "../useDevices";
import { decodeB64url as decodeFilter } from "@/tests/decodeB64url";
import { server, jsonWithTotal } from "@/tests/msw";
import { mockDevice } from "@/tests/factories";
import { createTestWrapper } from "@/tests/wrapper";

describe("buildFilter", () => {
  describe("search only", () => {
    it("encodes a name or tag value filter", () => {
      const result = decodeFilter(buildFilter("my-device", []));
      expect(result).toEqual([
        {
          type: "property",
          params: { name: "name", operator: "contains", value: "my-device" },
        },
        { type: "operator", params: { name: "or" } },
        {
          type: "property",
          params: {
            name: "tags.value",
            operator: "contains",
            value: "my-device",
          },
        },
      ]);
    });
  });

  describe("tags only", () => {
    it("encodes a tags filter", () => {
      const result = decodeFilter(buildFilter("", ["web", "prod"]));
      expect(result).toEqual([
        {
          type: "property",
          params: {
            name: "tags.name",
            operator: "contains",
            value: ["web", "prod"],
          },
        },
      ]);
    });
  });

  describe("search and tags combined", () => {
    it("groups the search conditions and requires the tags once", () => {
      const result = decodeFilter(buildFilter("srv", ["prod"]));
      expect(result).toEqual([
        {
          type: "group",
          params: [
            {
              type: "property",
              params: { name: "name", operator: "contains", value: "srv" },
            },
            { type: "operator", params: { name: "or" } },
            {
              type: "property",
              params: {
                name: "tags.value",
                operator: "contains",
                value: "srv",
              },
            },
          ],
        },
        { type: "operator", params: { name: "and" } },
        {
          type: "property",
          params: { name: "tags.name", operator: "contains", value: ["prod"] },
        },
      ]);
    });
  });

  describe("tag value filters", () => {
    it("requires each tag to hold its value", () => {
      const result = decodeFilter(
        buildFilter("", [], [{ name: "serial", value: "ABC123" }]),
      );
      expect(result).toEqual([
        {
          type: "property",
          params: { name: "tag:serial", operator: "eq", value: "ABC123" },
        },
      ]);
    });

    it("joins the search, the tags and two values within the 8-node cap", () => {
      const result = decodeFilter(
        buildFilter(
          "srv",
          ["prod"],
          [
            { name: "serial", value: "ABC123" },
            { name: "site", value: "lisbon" },
          ],
        ),
      );
      expect(result).toEqual([
        {
          type: "group",
          params: [
            {
              type: "property",
              params: { name: "name", operator: "contains", value: "srv" },
            },
            { type: "operator", params: { name: "or" } },
            {
              type: "property",
              params: {
                name: "tags.value",
                operator: "contains",
                value: "srv",
              },
            },
          ],
        },
        { type: "operator", params: { name: "and" } },
        {
          type: "property",
          params: { name: "tags.name", operator: "contains", value: ["prod"] },
        },
        {
          type: "property",
          params: { name: "tag:serial", operator: "eq", value: "ABC123" },
        },
        {
          type: "property",
          params: { name: "tag:site", operator: "eq", value: "lisbon" },
        },
      ]);
    });
  });

  describe("empty inputs", () => {
    it("returns an empty filter array when both are empty", () => {
      const result = decodeFilter(buildFilter("", []));
      expect(result).toEqual([]);
    });
  });

  describe("non-ASCII search value", () => {
    it("round-trips a non-ASCII search through base64url encoding", () => {
      const result = decodeFilter(buildFilter("¿", []));
      expect(result).toEqual([
        {
          type: "property",
          params: { name: "name", operator: "contains", value: "¿" },
        },
        { type: "operator", params: { name: "or" } },
        {
          type: "property",
          params: { name: "tags.value", operator: "contains", value: "¿" },
        },
      ]);
    });
  });
});

describe("useDevices — while the next page loads", () => {
  function servePage1ThenHang() {
    server.use(
      http.get("*/api/devices", ({ request }) => {
        if (new URL(request.url).searchParams.get("page") === "1")
          return jsonWithTotal([mockDevice({ uid: "page-1" })], 20);
        return new Promise(() => {});
      }),
    );
  }

  it("keeps the previous page's devices as placeholder with keepPreviousPage", async () => {
    servePage1ThenHang();
    const { result, rerender } = renderHook(
      ({ page }) => useDevices({ page, keepPreviousPage: true }),
      { wrapper: createTestWrapper(), initialProps: { page: 1 } },
    );
    await waitFor(() => expect(result.current.devices).toHaveLength(1));

    rerender({ page: 2 });

    await waitFor(() => expect(result.current.isPlaceholderData).toBe(true));
    expect(result.current.devices[0].uid).toBe("page-1");
    expect(result.current.totalCount).toBe(20);
  });

  it("empties the devices without keepPreviousPage", async () => {
    servePage1ThenHang();
    const { result, rerender } = renderHook(
      ({ page }) => useDevices({ page }),
      { wrapper: createTestWrapper(), initialProps: { page: 1 } },
    );
    await waitFor(() => expect(result.current.devices).toHaveLength(1));

    rerender({ page: 2 });

    await waitFor(() => expect(result.current.isLoading).toBe(true));
    expect(result.current.devices).toEqual([]);
  });
});

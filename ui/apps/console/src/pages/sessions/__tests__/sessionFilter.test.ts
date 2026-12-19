import { describe, it, expect } from "vitest";
import { decodeB64url } from "@/tests/decodeB64url";
import {
  buildSessionFilter,
  NO_SESSION_FILTERS,
  type SessionFilterParams,
} from "../sessionFilter";

function getStartedAtConditions(
  params: Partial<SessionFilterParams>,
  now = Date.parse("2026-12-15T12:00:00Z"),
) {
  const filter = buildSessionFilter(
    { ...NO_SESSION_FILTERS, ...params },
    { paid: true, now },
  );

  const nodes = filter ? decodeB64url(filter) : [];

  return (nodes as { params: { name?: string } }[])
    .filter((node) => node.params.name === "started_at")
    .map((node) => node.params);
}

describe("buildSessionFilter", () => {
  it.each([
    { started: "24h", gt: "2026-12-14T12:03:41.250Z" },
    { started: "7d", gt: "2026-12-08T12:03:41.250Z" },
    { started: "30d", gt: "2026-11-15T12:03:41.250Z" },
  ] as const)("counts $started back from now", ({ started, gt }) => {
    expect(
      getStartedAtConditions({ started }, Date.parse("2026-12-15T12:03:41.250Z")),
    ).toEqual([{ name: "started_at", operator: "gt", value: gt }]);
  });

  describe("custom range", () => {
    it("starts just before the first day and ends at the midnight after the last", () => {
      expect(
        getStartedAtConditions({ started: "custom", from: "2026-12-07", to: "2026-12-08" }),
      ).toEqual([
        { name: "started_at", operator: "gt", value: "2026-12-06T23:59:59.999999Z" },
        { name: "started_at", operator: "lt", value: "2026-12-09T00:00:00.000Z" },
      ]);
    });

    it("covers the same days when they are reversed", () => {
      expect(
        getStartedAtConditions({ started: "custom", from: "2026-12-08", to: "2026-12-07" }),
      ).toEqual([
        { name: "started_at", operator: "gt", value: "2026-12-06T23:59:59.999999Z" },
        { name: "started_at", operator: "lt", value: "2026-12-09T00:00:00.000Z" },
      ]);
    });

    it("leaves a side open when its day is empty", () => {
      expect(getStartedAtConditions({ started: "custom", to: "2026-12-08" })).toEqual([
        { name: "started_at", operator: "lt", value: "2026-12-09T00:00:00.000Z" },
      ]);
    });

    it.each(["yesterday", "2026-02-31", "0050-01-01"])("ignores %s as a day", (from) => {
      expect(
        getStartedAtConditions({ started: "custom", from, to: "2026-12-08" }),
      ).toEqual([
        { name: "started_at", operator: "lt", value: "2026-12-09T00:00:00.000Z" },
      ]);
    });

    it("ends a range at the epoch when its last day is the one before", () => {
      expect(getStartedAtConditions({ started: "custom", to: "1969-12-31" })).toEqual([
        { name: "started_at", operator: "lt", value: "1970-01-01T00:00:00.000Z" },
      ]);
    });

    it("leaves the end open when the last day is the last one the API can name", () => {
      expect(
        getStartedAtConditions({ started: "custom", from: "2026-12-07", to: "9999-12-31" }),
      ).toEqual([
        { name: "started_at", operator: "gt", value: "2026-12-06T23:59:59.999999Z" },
      ]);
    });
  });
});

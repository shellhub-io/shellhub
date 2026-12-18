import { describe, it, expect, beforeEach } from "vitest";
import {
  MAX_TAG_COLUMNS,
  useDeviceColumnsStore,
} from "@/stores/deviceColumnsStore";

const SCOPE = "user:tenant";

const columnsOf = (scope: string) =>
  useDeviceColumnsStore.getState().byScope[scope] ?? [];

describe("deviceColumnsStore", () => {
  beforeEach(() => {
    useDeviceColumnsStore.setState({ byScope: {} });
    localStorage.clear();
  });

  it("renames a column in place and leaves the others", () => {
    useDeviceColumnsStore.setState({
      byScope: { [SCOPE]: ["serial", "site"], other: ["serial"] },
    });

    useDeviceColumnsStore.getState().rename(SCOPE, "serial", "serial-number");

    expect(columnsOf(SCOPE)).toEqual(["serial-number", "site"]);
    expect(columnsOf("other")).toEqual(["serial"]);
  });

  it("refuses a column past the limit", () => {
    const tags = ["a", "b", "c", "d", "e"];
    useDeviceColumnsStore.setState({ byScope: { [SCOPE]: tags } });

    useDeviceColumnsStore.getState().show(SCOPE, "f");

    expect(columnsOf(SCOPE)).toHaveLength(MAX_TAG_COLUMNS);
    expect(columnsOf(SCOPE)).not.toContain("f");
  });
});

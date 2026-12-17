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
    useDeviceColumnsStore.setState({ byScope: {}, hiddenByScope: {} });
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

  it("lets device facts past the limit, since only user tags count", () => {
    const tags = ["a", "b", "c", "d", "e"];
    useDeviceColumnsStore.setState({ byScope: { [SCOPE]: tags } });

    useDeviceColumnsStore.getState().show(SCOPE, "shellhub.io/arch");
    useDeviceColumnsStore.getState().show(SCOPE, "f");

    expect(columnsOf(SCOPE)).toEqual([...tags, "shellhub.io/arch"]);
  });

  it("hides a built-in column and shows it again, in one namespace only", () => {
    useDeviceColumnsStore.setState({ hiddenByScope: { other: ["sshid"] } });
    const { toggleBuiltin } = useDeviceColumnsStore.getState();

    toggleBuiltin(SCOPE, "sshid");
    expect(useDeviceColumnsStore.getState().hiddenByScope).toEqual({
      [SCOPE]: ["sshid"],
      other: ["sshid"],
    });

    toggleBuiltin(SCOPE, "sshid");
    expect(useDeviceColumnsStore.getState().hiddenByScope).toEqual({
      [SCOPE]: [],
      other: ["sshid"],
    });
  });
});

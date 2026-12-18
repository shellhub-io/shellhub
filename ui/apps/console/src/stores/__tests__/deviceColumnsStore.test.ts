import { describe, it, expect, beforeEach } from "vitest";
import {
  columnKeys,
  columnViewOf,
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

  it("leaves a namespace without a choice alone on a rename", () => {
    useDeviceColumnsStore.getState().rename(SCOPE, "serial", "serial-number");

    expect(useDeviceColumnsStore.getState().byScope).toEqual({});
  });

  it("seeds a choice only where the user has none, and forgets it on reset", () => {
    useDeviceColumnsStore.setState({ byScope: { other: ["site"] } });
    const { seed, reset } = useDeviceColumnsStore.getState();

    seed(SCOPE, { tags: ["serial"], hidden: ["os"] });
    seed("other", { tags: ["serial"], hidden: ["os"] });
    expect(useDeviceColumnsStore.getState().byScope).toEqual({
      [SCOPE]: ["serial"],
      other: ["site"],
    });

    reset(SCOPE);
    expect(useDeviceColumnsStore.getState().byScope).toEqual({
      other: ["site"],
    });
    expect(useDeviceColumnsStore.getState().hiddenByScope).toEqual({
      other: ["os"],
    });
  });
});

describe("column keys", () => {
  it("lists the shown built-in columns, then a tag: key per tag column", () => {
    expect(
      columnKeys({ tags: ["serial", "shellhub.io/arch"], hidden: ["os"] }),
    ).toEqual(["sshid", "tags", "last_seen", "tag:serial", "tag:shellhub.io/arch"]);
  });

  it("reads back the view it wrote", () => {
    const view = { tags: ["serial", "site"], hidden: ["sshid" as const] };

    expect(columnViewOf(columnKeys(view))).toEqual(view);
  });

  it("drops unknown, empty and repeated keys and user tags past the limit", () => {
    const tags = ["a", "b", "c", "d", "e", "f"];

    expect(
      columnViewOf([
        "hostname",
        "tag:",
        "tag:a",
        "tag:a",
        ...tags.map((t) => `tag:${t}`),
        "tag:shellhub.io/arch",
      ]),
    ).toEqual({
      tags: ["a", "b", "c", "d", "e", "shellhub.io/arch"],
      hidden: ["sshid", "os", "tags", "last_seen"],
    });
  });
});

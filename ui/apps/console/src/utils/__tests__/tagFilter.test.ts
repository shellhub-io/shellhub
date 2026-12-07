import { describe, it, expect } from "vitest";
import { tagFilterActions } from "@/utils/tagFilter";

function applyTo(initial: string[]) {
  let tags = initial;
  const actions = tagFilterActions((fn) => {
    tags = fn(tags);
  });
  return { actions, tags: () => tags };
}

describe("tagFilterActions", () => {
  it("adds a tag to the end of the filter", () => {
    const filter = applyTo(["prod"]);

    filter.actions.add("edge");

    expect(filter.tags()).toEqual(["prod", "edge"]);
  });

  it("does not add a tag already in the filter", () => {
    const filter = applyTo(["prod", "edge"]);

    filter.actions.add("prod");

    expect(filter.tags()).toEqual(["prod", "edge"]);
  });

  it("removes a tag from the filter", () => {
    const filter = applyTo(["prod", "edge"]);

    filter.actions.remove("prod");

    expect(filter.tags()).toEqual(["edge"]);
  });

  it("clears the filter", () => {
    const filter = applyTo(["prod", "edge"]);

    filter.actions.clear();

    expect(filter.tags()).toEqual([]);
  });

  it("renames a tag in place", () => {
    const filter = applyTo(["prod", "edge", "lab"]);

    filter.actions.rename("edge", "gateway");

    expect(filter.tags()).toEqual(["prod", "gateway", "lab"]);
  });

  it("leaves the filter unchanged when the renamed tag is not in it", () => {
    const filter = applyTo(["prod"]);

    filter.actions.rename("edge", "gateway");

    expect(filter.tags()).toEqual(["prod"]);
  });
});

import { describe, expect, it } from "vitest";
import { attachableTagProblem, tagNameProblem } from "@/utils/tagName";

describe("tagNameProblem", () => {
  it.each([
    { what: "1 character", name: "a" },
    { what: "64 characters", name: "a".repeat(64) },
    { what: "mixed letters and numbers", name: "Web01" },
    { what: "dots, dashes and underscores", name: "rack_a1.web-01" },
    { what: "dots around a letter", name: "..a.." },
  ])("accepts a name of $what", ({ name }) => {
    expect(tagNameProblem(name)).toBeNull();
  });

  it.each([
    { what: "the empty name", name: "", hint: "At least 1 character", incomplete: true },
    { what: "a 65-character name", name: "a".repeat(65), hint: "At most 64 characters", incomplete: false },
    { what: "a name with a space", name: "web 01", hint: "Only letters, numbers, dots, dashes and underscores", incomplete: false },
    { what: "a name with a slash", name: "shellhub.io/arch", hint: "Only letters, numbers, dots, dashes and underscores", incomplete: false },
    { what: "a single dot", name: ".", hint: "Cannot be only dots", incomplete: false },
    { what: "two dots", name: "..", hint: "Cannot be only dots", incomplete: false },
    { what: "a 65-character name with a space", name: `${"a".repeat(64)} `, hint: "At most 64 characters", incomplete: false },
  ])('answers "$hint" for $what', ({ name, hint, incomplete }) => {
    expect(tagNameProblem(name)).toEqual({ hint, incomplete });
  });
});

describe("attachableTagProblem", () => {
  const long = "l".repeat(70);

  it("accepts a known tag whatever its length", () => {
    expect(attachableTagProblem(long, [long], true)).toBeNull();
  });

  it("checks an unknown name as a new tag when every tag is known", () => {
    expect(attachableTagProblem(long, ["other"], true)).toEqual({
      hint: "At most 64 characters",
      incomplete: false,
    });
  });

  it("lets an unknown name of up to 255 characters through when only some tags are known", () => {
    expect(attachableTagProblem(long, ["other"], false)).toBeNull();
  });

  it("still refuses a name no tag can hold when only some tags are known", () => {
    expect(attachableTagProblem("l".repeat(256), [], false)).toEqual({
      hint: "At most 255 characters",
      incomplete: false,
    });
    expect(attachableTagProblem("..", [], false)).toEqual({
      hint: "Cannot be only dots",
      incomplete: false,
    });
  });
});

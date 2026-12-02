import { describe, expect, it } from "vitest";
import { mix } from "../color";

describe("mix", () => {
  it.each([
    [0, "rgb(0,0,0)"],
    [0.5, "rgb(128,64,10)"],
    [1, "rgb(255,128,20)"],
    [-1, "rgb(0,0,0)"],
    [2, "rgb(255,128,20)"],
  ])("blends %d of the way from the first colour to the second", (t, rgb) => {
    expect(mix("#000000", "#ff8014", t)).toBe(rgb);
  });
});

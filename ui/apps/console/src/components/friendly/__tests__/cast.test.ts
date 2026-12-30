import { describe, expect, it } from "vitest";
import { castStyle } from "../cast";

describe("castStyle", () => {
  it.each([
    { shown: "the theme's red", background: "#22263a", alarm: "#cc3344" },
    {
      shown: "its bright red over a red like its own",
      background: "#cc3344",
      alarm: "#ffb3b3",
    },
    {
      shown: "its text over one like both",
      background: "#e87777",
      alarm: "#1a1a1a",
    },
    {
      shown: "the red, over a background it cannot read",
      background: "crimson",
      alarm: "#cc3344",
    },
  ])("marks a recording in $shown", ({ background, alarm }) => {
    expect(
      castStyle({
        background,
        foreground: "#1a1a1a",
        red: "#cc3344",
        brightRed: "#ffb3b3",
      }),
    ).toMatchObject({ "--cast-alarm": alarm });
  });
});

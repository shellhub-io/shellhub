import { describe, expect, it } from "vitest";
import { gazeAt } from "../gaze";

describe("gazeAt", () => {
  it("looks towards the pointer", () => {
    const upLeft = gazeAt(-60, -60);

    expect(upLeft?.x).toBeLessThan(0);
    expect(upLeft?.y).toBeLessThan(0);
  });

  it("does not turn further once the eye is at its edge", () => {
    expect(gazeAt(100, 0)).toEqual(gazeAt(170, 0));
  });

  it("does not notice a pointer far away", () => {
    expect(gazeAt(600, 0)).toBeNull();
  });
});

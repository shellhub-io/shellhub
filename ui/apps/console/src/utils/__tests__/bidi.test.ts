import { describe, expect, it } from "vitest";
import { clientDisplayName, isolate } from "../bidi";

describe("isolate", () => {
  it("wraps the text in first-strong isolate marks", () => {
    expect(isolate("\u202eevil")).toBe("\u2068\u202eevil\u2069");
  });
});

describe("clientDisplayName", () => {
  it.each([
    ["the name a client registered", "Claude", "Claude"],
    ["a fallback for an empty name", "", "An unnamed AI client"],
    ["a fallback for a name of spaces", "   ", "An unnamed AI client"],
  ])("gives %s", (_label, name, shown) => {
    expect(clientDisplayName(name)).toBe(shown);
  });
});

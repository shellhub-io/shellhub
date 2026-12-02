import { describe, it, expect } from "vitest";
import layout from "../layouts/Base.astro?raw";

describe("the page layout", () => {
  const doc = new DOMParser().parseFromString(
    layout.slice(layout.indexOf("<!doctype")),
    "text/html",
  );

  it("opts the document out of browser auto-translation", () => {
    expect(doc.documentElement.getAttribute("translate")).toBe("no");
  });

  it("opts out of Google Translate's page-level toolbar", () => {
    const meta = doc.querySelector('meta[name="google"]');

    expect(meta?.getAttribute("content")).toBe("notranslate");
  });
});

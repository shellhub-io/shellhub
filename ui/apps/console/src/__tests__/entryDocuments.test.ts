import { describe, it, expect } from "vitest";
// eslint-disable-next-line no-restricted-imports -- index.html is outside src, where @/ does not reach
import indexHtml from "../../index.html?raw";

describe("index.html", () => {
  const doc = new DOMParser().parseFromString(indexHtml, "text/html");

  it("opts the document out of browser auto-translation", () => {
    expect(doc.documentElement.getAttribute("translate")).toBe("no");
  });

  it("opts out of Google Translate's page-level toolbar", () => {
    const meta = doc.querySelector('meta[name="google"]');

    expect(meta?.getAttribute("content")).toBe("notranslate");
  });
});

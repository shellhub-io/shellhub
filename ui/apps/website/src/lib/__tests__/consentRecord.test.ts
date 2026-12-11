import { describe, expect, it } from "vitest";
import { parseConsentRecord } from "../consentRecord";

const record = {
  consent_id: "0b6c3c8e-7f0a-4d6e-9a51-2f4c9d1e8a77",
  categories: ["analytics", "chat"],
  revision: 1,
  language: "pt-BR",
  page: "/pt-br/pricing",
};

describe("parseConsentRecord", () => {
  it("accepts what the banner sends", () => {
    expect(parseConsentRecord(record)).toEqual(record);
  });

  it("accepts a choice with no optional purpose", () => {
    expect(parseConsentRecord({ ...record, categories: [] })).toEqual({
      ...record,
      categories: [],
    });
  });

  it.each([
    ["a body that is not an object", "yes"],
    ["a consent id that is not a UUID", { ...record, consent_id: "abc" }],
    ["an unknown purpose", { ...record, categories: ["necessary"] }],
    ["a repeated purpose", { ...record, categories: ["chat", "chat"] }],
    ["a fractional revision", { ...record, revision: 1.5 }],
    ["a revision over the bound", { ...record, revision: 1001 }],
    ["an unknown language", { ...record, language: "fr" }],
    ["a page that is not a path", { ...record, page: "https://x.io/" }],
    ["a page over 200 characters", { ...record, page: `/${"a".repeat(200)}` }],
  ])("rejects %s", (_, body) => {
    expect(parseConsentRecord(body)).toBeNull();
  });
});

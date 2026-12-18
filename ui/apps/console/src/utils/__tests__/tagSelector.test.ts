import { describe, expect, it } from "vitest";
import {
  formatTagSelector,
  parseTagSelector,
  tagLabel,
  tagSelectorEntry,
  tagSelectorLabel,
} from "@/utils/tagSelector";

describe("parseTagSelector", () => {
  it.each([
    ["production", { name: "production" }],
    ["site=lisbon", { name: "site", value: "lisbon" }],
    ["site=", { name: "site", value: "" }],
    ["query=a=b", { name: "query", value: "a=b" }],
  ])("splits %s", (entry, selector) => {
    expect(parseTagSelector(entry)).toEqual(selector);
  });
});

describe("formatTagSelector", () => {
  it.each([
    [{ name: "production" }, "production"],
    [{ name: "site", value: "lisbon" }, "site=lisbon"],
    [{ name: "site", value: "" }, "site="],
  ])("joins %o", (selector, entry) => {
    expect(formatTagSelector(selector)).toBe(entry);
  });
});

describe("tagSelectorEntry", () => {
  it.each([
    [{ name: "site", value: "lisbon" }, "site=lisbon"],
    [{ name: "site", value: null }, "site"],
    [{ name: "site" }, "site"],
  ])("reads %o back as %s", (tag, entry) => {
    expect(tagSelectorEntry(tag)).toBe(entry);
  });
});

describe("tagSelectorLabel", () => {
  it.each([
    ["production", "production"],
    ["site=lisbon", "site = lisbon"],
  ])("labels %s as %s", (entry, label) => {
    expect(tagSelectorLabel(entry)).toBe(label);
  });
});

describe("tagLabel", () => {
  it.each([
    [{ name: "production" }, "production"],
    [{ name: "production", value: null }, "production"],
    [{ name: "site", value: "lisbon" }, "site = lisbon"],
  ])("labels %o as %s", (tag, label) => {
    expect(tagLabel(tag)).toBe(label);
  });
});

import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { TextEditsLimits } from "../textEditsProtocol";
import {
  InvalidRequest,
  parseBatch,
  parseChoice,
  sourceOf,
  trustedRequest,
} from "../textEditsServer";

const edit = {
  id: "/pricing#a1",
  page: "/pricing",
  lang: "en",
  before: "Old text",
  after: "New text",
  note: "shorter",
  context: "<p> in section",
};

describe("parseBatch", () => {
  it("keeps every known field of an edit", () => {
    expect(parseBatch(JSON.stringify({ edits: [edit] }))).toEqual({
      edits: [edit],
    });
  });

  it("drops keys the panel never sends", () => {
    const body = JSON.stringify({
      edits: [{ ...edit, source: "planted", extra: 1 }],
      extra: true,
    });

    expect(parseBatch(body)).toEqual({ edits: [edit] });
  });

  it("keeps the batch note and the confirmed choice", () => {
    const choice = { id: "/x#1", option: "A" };

    expect(
      parseBatch(JSON.stringify({ edits: [edit], note: "all of it", choice })),
    ).toEqual({ edits: [edit], note: "all of it", choice });
  });

  it("refuses a batch whose choice has no option", () => {
    expect(() =>
      parseBatch(JSON.stringify({ edits: [], choice: { id: "/x#1" } })),
    ).toThrow(InvalidRequest);
  });

  it("reads a missing field as empty", () => {
    expect(
      parseBatch(JSON.stringify({ edits: [{ id: "x" }] })).edits[0],
    ).toEqual({
      id: "x",
      page: "",
      lang: "",
      before: "",
      after: "",
      note: "",
      context: "",
    });
  });

  it.each([
    ["a body that is not JSON", "{"],
    ["a body that is not an object", "[]"],
    ["edits that are not a list", JSON.stringify({ edits: {} })],
    [
      "more edits than the limit",
      JSON.stringify({ edits: Array(TextEditsLimits.edits + 1).fill(edit) }),
    ],
    [
      "a text over the limit",
      JSON.stringify({
        edits: [{ ...edit, before: "x".repeat(TextEditsLimits.text + 1) }],
      }),
    ],
    [
      "a note over the limit",
      JSON.stringify({ edits: [], note: "x".repeat(TextEditsLimits.note + 1) }),
    ],
    [
      "a field that is not text",
      JSON.stringify({ edits: [{ ...edit, page: 1 }] }),
    ],
  ])("refuses %s", (_, body) => {
    expect(() => parseBatch(body)).toThrow(InvalidRequest);
  });
});

describe("field limits", () => {
  it.each<[keyof typeof edit, number]>([
    ["id", TextEditsLimits.id],
    ["page", TextEditsLimits.page],
    ["lang", TextEditsLimits.lang],
    ["before", TextEditsLimits.text],
    ["after", TextEditsLimits.text],
    ["note", TextEditsLimits.note],
    ["context", TextEditsLimits.context],
  ])(
    "keeps an edit's %s at its limit of %i and refuses one over it",
    (field, limit) => {
      const at = { ...edit, [field]: "x".repeat(limit) };
      const over = { ...edit, [field]: "x".repeat(limit + 1) };

      expect(
        parseBatch(JSON.stringify({ edits: [at] })).edits[0][field],
      ).toHaveLength(limit);
      expect(() => parseBatch(JSON.stringify({ edits: [over] }))).toThrow(
        InvalidRequest,
      );
    },
  );

  it("refuses a choice id over its limit", () => {
    expect(() =>
      parseChoice({ id: "x".repeat(TextEditsLimits.id + 1), option: "A" }),
    ).toThrow(InvalidRequest);
  });
});

describe("parseChoice", () => {
  it("keeps the id and the option and nothing else", () => {
    expect(parseChoice({ id: "/x#1", option: "A", extra: true })).toEqual({
      id: "/x#1",
      option: "A",
    });
  });

  it.each([
    ["no option", { id: "/x#1" }],
    ["no id", { option: "A" }],
    [
      "an option over the limit",
      { id: "/x#1", option: "x".repeat(TextEditsLimits.text + 1) },
    ],
    ["a value that is not an object", "A"],
  ])("refuses a choice with %s", (_, value) => {
    expect(() => parseChoice(value)).toThrow(InvalidRequest);
  });
});

describe("trustedRequest", () => {
  it.each<[string, { host?: string; origin?: string }, boolean]>([
    [
      "localhost from its own page",
      { host: "localhost:8082", origin: "http://localhost:8082" },
      true,
    ],
    [
      "a *.localhost proxy name from its own page",
      { host: "website.x.localhost", origin: "http://website.x.localhost" },
      true,
    ],
    ["an IP literal without Origin", { host: "192.168.0.10:8082" }, true],
    [
      "an IPv6 literal",
      { host: "[::1]:8082", origin: "http://[::1]:8082" },
      true,
    ],
    [
      "a rebound public name",
      { host: "evil.test:8082", origin: "http://evil.test:8082" },
      false,
    ],
    [
      "another origin on a loopback host",
      { host: "localhost:8082", origin: "https://evil.test" },
      false,
    ],
    [
      "another port on the same loopback host",
      { host: "localhost:8082", origin: "http://localhost:3000" },
      false,
    ],
    ["no Host", { origin: "http://localhost:8082" }, false],
  ])("for %s is %s", (_, headers, trusted) => {
    expect(trustedRequest(headers)).toBe(trusted);
  });
});

describe("sourceOf", () => {
  let root: string;

  beforeAll(() => {
    root = mkdtempSync(join(tmpdir(), "text-edits-"));
    mkdirSync(join(root, "messages"));
    mkdirSync(join(root, "src", "views"), { recursive: true });
    writeFileSync(
      join(root, "messages", "en.json"),
      JSON.stringify({
        cta_title: "Ready to connect to your devices?",
        fleet_before: "Built for devices nobody will click",
        fleet_accent: "one by one.",
        footer_enterprise: "Enterprise",
        nav_or: "one",
      }),
    );
    writeFileSync(
      join(root, "messages", "pt-BR.json"),
      JSON.stringify({ enterprise_switch: "Como o Enterprise roda" }),
    );
    writeFileSync(
      join(root, "src", "views", "Hero.tsx"),
      "export const Hero = () => (\n  <p>Inline copy that lives in a component.</p>\n);\n",
    );
    writeFileSync(
      join(root, "src", "views", "Long.tsx"),
      "export const Long = () => (\n  <p>\n    Every device in your fleet answers one command\n    over SSH without a VPN.\n  </p>\n);\n",
    );
  });

  afterAll(() => rmSync(root, { recursive: true, force: true }));

  it("skips a messages file it cannot parse", () => {
    const broken = join(root, "messages", "aa-half-edited.json");
    writeFileSync(broken, "{");
    try {
      expect(sourceOf(root, "Ready to connect to your devices?")).toBe(
        "messages/en.json → cta_title",
      );
    } finally {
      rmSync(broken);
    }
  });

  it.each([
    [
      "a whole message",
      "Ready to connect to your devices?",
      "messages/en.json → cta_title",
    ],
    [
      "a heading made of several messages",
      "Built for devices nobody will click one by one.",
      "messages/en.json → fleet_before + fleet_accent",
    ],
    [
      "text written in a component",
      "Inline copy that lives in a component.",
      "src/views/Hero.tsx:2",
    ],
    [
      "a long text whose first eight words share a line in a component",
      "Every device in your fleet answers one command over SSH without a VPN.",
      "src/views/Long.tsx:3",
    ],
    [
      "an exact message in a later file before parts in an earlier one",
      "Como o Enterprise roda",
      "messages/pt-BR.json → enterprise_switch",
    ],
  ])("finds %s", (_, text, source) => {
    expect(sourceOf(root, text)).toBe(source);
  });

  it.each([
    ["text found nowhere", "Nothing like this exists"],
    ["empty text", ""],
  ])("names no source for %s", (_, text) => {
    expect(sourceOf(root, text)).toBeUndefined();
  });
});

import { describe, expect, it } from "vitest";
import { overlay } from "../overlay";

const base = {
  slug: "connect",
  title: "Connect",
  cards: [
    { title: "SSH", body: "Native SSH" },
    { title: "Web", body: "A terminal" },
  ],
};

describe("overlay", () => {
  it("replaces the strings the text gives and keeps the rest", () => {
    expect(
      overlay(base, {
        title: "Conectar",
        cards: [{ body: "SSH nativo" }, { title: "Navegador" }],
      }),
    ).toEqual({
      slug: "connect",
      title: "Conectar",
      cards: [
        { title: "SSH", body: "SSH nativo" },
        { title: "Navegador", body: "A terminal" },
      ],
    });
  });

  it("rejects a list of another length", () => {
    expect(() => overlay(base, { cards: [{ title: "SSH" }] })).toThrow(
      ".cards: expected a list of 2",
    );
  });

  it("rejects a key the base does not have", () => {
    expect(() =>
      overlay(base, { subtitle: "x" } as unknown as Parameters<
        typeof overlay<typeof base>
      >[1]),
    ).toThrow(".subtitle: not in the base");
  });
});

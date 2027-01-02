import { describe, expect, it } from "vitest";
import { needsSignature, requestSignature } from "../signedRequest";

const list = "http://localhost/api/containers?search=a%20b";

describe("needsSignature", () => {
  it.each([
    [list, false],
    ["http://localhost/api/devices/d1/containers/aa/logs?login=a", true],
    ["http://localhost/api/containers/hosts", false],
    ["http://localhost/api/devices/d1", false],
    ["http://localhost/api/container-policies", false],
  ])("%s: %s", (url, wanted) => {
    expect(needsSignature(new Request(url))).toBe(wanted);
  });
});

describe("requestSignature", () => {
  it("signs the method, the path with its query, the time and the nonce", async () => {
    const { privateKey, publicKey } = await crypto.subtle.generateKey(
      { name: "Ed25519" },
      false,
      ["sign", "verify"],
    );

    const value = await requestSignature(
      new Request(list, { method: "POST" }),
      { privateKey, publicKeyLine: "", fingerprint: "SHA256:mine" },
      1700000000000,
      "once",
    );

    const [fingerprint, at, nonce, signature] = value.split(" ");
    expect([fingerprint, at, nonce]).toEqual([
      "SHA256:mine",
      "1700000000000",
      "once",
    ]);
    expect(
      await crypto.subtle.verify(
        { name: "Ed25519" },
        publicKey,
        Buffer.from(signature, "base64"),
        new TextEncoder().encode(
          "shellhub-request-v1\nPOST\n/api/containers?search=a%20b\n1700000000000\nonce",
        ),
      ),
    ).toBe(true);
  });
});

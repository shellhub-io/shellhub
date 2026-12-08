import { describe, it, expect } from "vitest";
import {
  buildAgentInstallCommand,
  noProxyError,
  proxyUrlError,
} from "../agentInstallCommand";

const origin = "https://shellhub.example.com";

describe("buildAgentInstallCommand", () => {
  it("pipes install.sh to sh with no options", () => {
    expect(buildAgentInstallCommand({ origin, method: "auto" })).toBe(
      "curl -sSf https://shellhub.example.com/install.sh | sh",
    );
  });

  it("quotes every value, escaping an embedded single quote", () => {
    expect(
      buildAgentInstallCommand({
        origin,
        method: "docker",
        credential: { name: "TENANT_ID", value: "tenant" },
        hostname: "it's-mine",
        identity: "$(id)",
        keepaliveInterval: 15,
      }),
    ).toBe(
      "curl -sSf https://shellhub.example.com/install.sh | INSTALL_METHOD='docker' TENANT_ID='tenant' PREFERRED_HOSTNAME='it'\\''s-mine' PREFERRED_IDENTITY='$(id)' KEEPALIVE_INTERVAL='15' sh",
    );
  });

  it("sends the bootstrap download and install.sh through the proxy", () => {
    expect(
      buildAgentInstallCommand({
        origin,
        method: "auto",
        credential: { name: "PROVISIONING_KEY", value: "key" },
        proxy: "http://alice:s3cret@proxy.example:3128",
        noProxy: "localhost,.internal",
      }),
    ).toBe(
      "curl -sSf -x 'http://alice:s3cret@proxy.example:3128' --noproxy 'localhost,.internal' https://shellhub.example.com/install.sh | HTTPS_PROXY='http://alice:s3cret@proxy.example:3128' HTTP_PROXY='http://alice:s3cret@proxy.example:3128' NO_PROXY='localhost,.internal' PROVISIONING_KEY='key' sh",
    );
  });

  it("leaves out --noproxy and NO_PROXY when no bypass is given", () => {
    const command = buildAgentInstallCommand({
      origin,
      method: "auto",
      proxy: "socks5://proxy.example:1080",
    });

    expect(command).toBe(
      "curl -sSf -x 'socks5://proxy.example:1080' https://shellhub.example.com/install.sh | HTTPS_PROXY='socks5://proxy.example:1080' HTTP_PROXY='socks5://proxy.example:1080' sh",
    );
  });

  it("ignores a bypass list without a proxy", () => {
    expect(
      buildAgentInstallCommand({
        origin,
        method: "auto",
        noProxy: "localhost",
      }),
    ).toBe("curl -sSf https://shellhub.example.com/install.sh | sh");
  });
});

describe("proxyUrlError", () => {
  it.each([
    "http://proxy.example:3128",
    "https://proxy.example:3129",
    "socks5://alice:s3cret@proxy.example:1080",
    "socks5h://proxy.example:1080",
    "http://user:pa%5Ess%25@proxy.example:3128",
    "",
  ])("accepts %j", (value) => {
    expect(proxyUrlError(value)).toBe("");
  });

  it.each([
    ["ftp://proxy.example", /https:\/\/.*socks5h:\/\//],
    ["proxy.example:3128", /https:\/\/.*socks5h:\/\//],
    ["http://", /https:\/\/.*socks5h:\/\//],
    ["http://alice:pa ss@proxy.example:3128", /spaces/],
    ["http://alice:pa/ss@proxy.example:3128", /%2F/],
    ["http://alice:12/ss@proxy.example:3128", /%2F/],
    ["http://user:pa^ss@proxy.example:3128", /Percent-encode/],
    ["http://user:50%@proxy.example:3128", /Percent-encode/],
    ["http://usér:pass@proxy.example:3128", /Percent-encode/],
    ["http://proxy.example:3128#x", /#/],
    [`http://${"a".repeat(2048)}:3128`, /2048/],
  ])("refuses %j with %s", (value, message) => {
    expect(proxyUrlError(value)).toMatch(message);
  });
});

describe("noProxyError", () => {
  it.each(["", "localhost", "localhost,.internal,10.0.0.0/8"])(
    "accepts %j",
    (value) => {
      expect(noProxyError(value)).toBe("");
    },
  );

  it.each([
    ["local host", /space/],
    ["localhost,#internal", /#/],
    ["a".repeat(254), /253/],
    [Array(200).fill("host.a").join(","), /1024/],
  ])("refuses %j with %s", (value, message) => {
    expect(noProxyError(value)).toMatch(message);
  });
});

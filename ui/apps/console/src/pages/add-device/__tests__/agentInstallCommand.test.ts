import { describe, it, expect } from "vitest";
import { buildAgentInstallCommand } from "../agentInstallCommand";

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
});

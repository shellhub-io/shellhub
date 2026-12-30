import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { afterEach, describe, expect, it, vi } from "vitest";
import { server } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import AboutTheScript from "../AboutTheScript";
import { publishedScript } from "../scriptQuestion";

afterEach(() => {
  vi.restoreAllMocks();
});

describe("publishedScript", () => {
  it.each([
    ["v0.33.0", "v0.33.0"],
    ["v0.34.0-rc.1", "v0.34.0-rc.1"],
    ["latest", "master"],
    [undefined, "master"],
  ])("for version %s reads %s", (version, ref) => {
    expect(publishedScript(version)).toBe(
      `https://raw.githubusercontent.com/shellhub-io/shellhub/${ref}/install.sh`,
    );
  });
});

describe("AboutTheScript", () => {
  it("opens the assistant with the question about this server's script", async () => {
    const user = userEvent.setup();
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    server.use(
      http.get("*/info", () => HttpResponse.json({ version: "v0.33.0" })),
    );
    render(<AboutTheScript />, { wrapper: createTestWrapper() });

    await user.click(screen.getByRole("button", { name: "Ask AI" }));
    await user.click(
      await screen.findByRole("menuitem", { name: "Ask Claude" }),
    );

    const [url, , features] = open.mock.calls[0];
    const target = new URL(String(url));
    expect(target.host).toBe("claude.ai");
    expect(target.searchParams.get("q")).toContain(
      `curl -sSf ${window.location.origin}/install.sh | sh`,
    );
    expect(features).toContain("noopener");
  });
});

import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import type { ApiKey } from "@/client";
import { ClipboardProvider } from "@/components/common/ClipboardProvider";
import { mockApiKey } from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import Ai from "../Ai";

let agents: ApiKey[] = [];

function renderAi() {
  render(
    <ClipboardProvider>
      <Ai />
    </ClipboardProvider>,
    { wrapper: createTestWrapper({ initialEntries: ["/ai"] }) },
  );
  return userEvent.setup();
}

beforeEach(() => {
  agents = [];
  seedAuthStore({ role: "owner" });
  server.use(
    http.get("*/info", () => HttpResponse.json({})),
    http.get("*/api/namespaces/api-key", () => jsonWithTotal(agents)),
    http.get("*/api/access-policies", () => jsonWithTotal([])),
    ...defaultHandlers,
  );
});

describe("friendly AI page", () => {
  it("adds the agent that was picked", async () => {
    const user = renderAi();

    await user.click(screen.getByRole("button", { name: "Codex" }));

    const dialog = screen.getByRole("dialog");
    expect(
      within(dialog).getByRole("button", { name: "Codex", pressed: true }),
    ).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Name")).toHaveValue("codex");
  });

  it("leads to the agents already there", async () => {
    agents = [mockApiKey(), mockApiKey({ id: "two", name: "codex" })];
    renderAi();

    expect(
      await screen.findByRole("link", { name: "See your 2 agents" }),
    ).toHaveAttribute("href", "/team?tab=ai-agents");
  });
});

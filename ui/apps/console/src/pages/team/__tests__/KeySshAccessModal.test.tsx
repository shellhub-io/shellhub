import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { server, jsonWithTotal } from "@/tests/msw";
import { defaultHandlers } from "@/tests/handlers";
import { mockApiKey, mockNamespace } from "@/tests/factories";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import KeySshAccessModal from "../KeySshAccessModal";

vi.mock("@/components/common/Modal", async () => ({
  default: (await import("@/tests/mocks")).MockModal,
}));

function renderModal(type: "api" | "mcp") {
  render(
    <KeySshAccessModal
      open
      apiKey={mockApiKey({ type })}
      onClose={vi.fn()}
    />,
    { wrapper: createTestWrapper({ initialEntries: ["/team"] }) },
  );
}

describe("KeySshAccessModal", () => {
  beforeEach(() => {
    seedAuthStore();
    server.use(
      http.get("*/api/namespaces/api-key/:name/ssh-identities", () =>
        HttpResponse.json([]),
      ),
      http.get("*/api/access-policies", () => jsonWithTotal([])),
      http.get("*/api/namespaces/:tenant", () =>
        HttpResponse.json(mockNamespace()),
      ),
      ...defaultHandlers,
    );
  });

  it("offers to add an SSH key to an ordinary API key", async () => {
    renderModal("api");

    expect(
      await screen.findByRole("button", { name: /add ssh key/i }),
    ).toBeInTheDocument();
  });

  it("offers no way to add a key to an MCP connection, whose AI client asks for its own", async () => {
    renderModal("mcp");

    expect(
      await screen.findByText(/the AI client asks for its own key/i),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^add/i })).not.toBeInTheDocument();
  });
});

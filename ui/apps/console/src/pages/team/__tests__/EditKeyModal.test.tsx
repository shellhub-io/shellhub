import { describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { mockApiKey } from "@/tests/factories";
import { createTestWrapper } from "@/tests/wrapper";
import EditKeyModal from "../EditKeyModal";

vi.mock("@/components/common/Modal", async () => ({
  default: (await import("@/tests/mocks")).MockModal,
}));

function renderModal(type: "api" | "mcp") {
  render(
    <EditKeyModal open onClose={vi.fn()} apiKey={mockApiKey({ type })} />,
    { wrapper: createTestWrapper() },
  );
}

describe("EditKeyModal", () => {
  it("lets an ordinary API key be renamed", () => {
    renderModal("api");

    expect(screen.getByLabelText("Name")).not.toHaveAttribute("readonly");
  });

  it("keeps an MCP connection's name, which names its SSH key file", () => {
    renderModal("mcp");

    expect(screen.getByLabelText("Name")).toHaveAttribute("readonly");
    expect(
      screen.getByText(/names the file its AI client keeps its SSH key in/i),
    ).toBeInTheDocument();
  });
});

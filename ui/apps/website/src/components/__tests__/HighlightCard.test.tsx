import { render, screen } from "@testing-library/react";
import { describe, it, expect } from "vitest";
import { HighlightCard } from "@/components";

describe("HighlightCard", () => {
  it("renders content and forwards HTML attributes", () => {
    render(
      <HighlightCard
        color="primary"
        // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- the test passes a role through to check HighlightCard forwards it
        role="region"
        aria-label="Feature"
        className="p-8"
      >
        Card content
      </HighlightCard>,
    );

    const card = screen.getByRole("region", { name: "Feature" });
    expect(card).toHaveTextContent("Card content");
    expect(card).toHaveClass("bg-card", "p-8");
  });
});

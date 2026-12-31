import { C } from "@shellhub/design-system/constants";
import { render, screen } from "@testing-library/react";
import { describe, it, expect } from "vitest";
import { InfoCard } from "@/components";

const color = C.primary;

function StarIcon(props: React.SVGProps<SVGSVGElement>) {
  return (
    <svg role="img" aria-label="Star" {...props}>
      <path d="M0 0" />
    </svg>
  );
}

function renderCard() {
  return render(
    <InfoCard
      icon={StarIcon}
      color={color}
      title="Title"
      description="Description"
    />,
  );
}

describe("InfoCard", () => {
  describe("layout", () => {
    it("renders icon with w-5 h-5 and color, plus title and description", () => {
      renderCard();

      const icon = screen.getByRole("img", { name: "Star" });
      expect(icon).toHaveClass("w-5", "h-5");
      expect(icon).toHaveStyle({ color });
      expect(
        screen.getByRole("heading", { name: "Title" }),
      ).toBeInTheDocument();
      expect(screen.getByText("Description")).toBeInTheDocument();
    });

    it("applies color to icon container background and border", () => {
      const { container } = renderCard();

      // eslint-disable-next-line testing-library/no-container, testing-library/no-node-access -- the icon container is a decorative box with no role or name
      const iconContainer = container.querySelector(".w-10.h-10");
      expect(iconContainer).toHaveStyle({
        backgroundColor: `${color}15`,
        borderColor: `${color}25`,
      });
    });

    it("renders icon container with mb-4 (no flex row)", () => {
      const { container } = renderCard();

      // eslint-disable-next-line testing-library/no-container, testing-library/no-node-access -- the icon container is a decorative box with no role or name
      const iconContainer = container.querySelector(".w-10.h-10");
      expect(iconContainer).toHaveClass("mb-4");
      // eslint-disable-next-line testing-library/no-node-access -- the card body holding the icon container is a layout box with no role or name
      expect(iconContainer?.parentElement).not.toHaveClass("flex");
    });
  });

  describe("accessibility", () => {
    it("renders title as an h4 heading", () => {
      renderCard();
      expect(screen.getByRole("heading", { name: "Title" }).tagName).toBe("H4");
    });
  });
});

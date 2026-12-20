import { render, screen } from "@testing-library/react";
import { describe, it, expect } from "vitest";
import PlatformBadge from "../PlatformBadge";

describe("PlatformBadge", () => {
  it.each([
    ["docker", "Docker", "accent-blue"],
    ["native", "Native", "accent-green"],
  ] as const)("the %s variant reads '%s' in %s", (platform, label, colour) => {
    render(<PlatformBadge platform={platform} />);
    expect(screen.getByText(label)).toHaveClass(
      `bg-${colour}/10`,
      `text-${colour}`,
    );
  });
});

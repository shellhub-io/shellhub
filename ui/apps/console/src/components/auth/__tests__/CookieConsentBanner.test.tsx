import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { withTagManager } from "@/tests/tagManager";
import CookieConsentBanner from "../CookieConsentBanner";

describe("CookieConsentBanner", () => {
  withTagManager();

  it("keeps the bottom of the page clear while it asks, and gives it back once answered", async () => {
    render(<CookieConsentBanner />);

    expect(document.body.style.paddingBottom).not.toBe("");
    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: "Reject all" }));

    expect(document.body.style.paddingBottom).toBe("");
  });
});

import { render, screen } from "@testing-library/react";
import { describe, it, expect } from "vitest";
import NoticeBanner from "@/components/common/NoticeBanner";

describe("NoticeBanner", () => {
  describe("visibility toggle", () => {
    it("collapsed (visible=false) has grid-rows-[0fr], aria-hidden=true, and inert on the outer wrapper", () => {
      const { container } = render(
        <NoticeBanner visible={false} severity="error">
          Message
        </NoticeBanner>,
      );
      // eslint-disable-next-line testing-library/no-node-access -- the collapsing wrapper is a layout box with no role or name
      const outer = container.firstChild as HTMLElement;
      expect(outer.className).toContain("grid-rows-[0fr]");
      expect(outer).toHaveAttribute("aria-hidden", "true");
      expect(outer).toHaveAttribute("inert");
    });

    it("expanded (visible=true) has grid-rows-[1fr], no aria-hidden, and no inert on the outer wrapper", () => {
      const { container } = render(
        <NoticeBanner visible={true} severity="error">
          Message
        </NoticeBanner>,
      );
      // eslint-disable-next-line testing-library/no-node-access -- the collapsing wrapper is a layout box with no role or name
      const outer = container.firstChild as HTMLElement;
      expect(outer.className).toContain("grid-rows-[1fr]");
      expect(outer).not.toHaveAttribute("aria-hidden");
      expect(outer).not.toHaveAttribute("inert");
    });
  });

  describe("severity role / aria-live", () => {
    it("severity=error uses role=alert and aria-live=assertive on the strip", () => {
      render(
        <NoticeBanner visible={true} severity="error">
          Message
        </NoticeBanner>,
      );
      expect(screen.getByRole("alert")).toHaveAttribute(
        "aria-live",
        "assertive",
      );
    });

    it("severity=warning uses role=status and aria-live=polite on the strip", () => {
      render(
        <NoticeBanner visible={true} severity="warning">
          Message
        </NoticeBanner>,
      );
      expect(screen.getByRole("status")).toHaveAttribute("aria-live", "polite");
    });
  });
});

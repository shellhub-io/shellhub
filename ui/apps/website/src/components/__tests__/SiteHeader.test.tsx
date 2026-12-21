import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, it, expect } from "vitest";
import { SiteHeader } from "@/components/SiteHeader";

function renderSiteHeader() {
  return render(<SiteHeader />);
}

describe("SiteHeader", () => {
  it("opening one dropdown closes the other", async () => {
    const user = userEvent.setup();
    renderSiteHeader();
    const nav = screen.getByRole("navigation", { name: "Main" });
    const solutions = within(nav).getByRole("button", {
      name: /use cases/i,
    });
    const resources = within(nav).getByRole("button", {
      name: /product/i,
    });

    await user.click(solutions);
    expect(solutions).toHaveAttribute("aria-expanded", "true");

    await user.click(resources);
    expect(resources).toHaveAttribute("aria-expanded", "true");
    expect(solutions).toHaveAttribute("aria-expanded", "false");
  });

  it("Escape closes an open dropdown", async () => {
    const user = userEvent.setup();
    renderSiteHeader();
    const nav = screen.getByRole("navigation", { name: "Main" });
    const solutions = within(nav).getByRole("button", {
      name: /use cases/i,
    });

    await user.click(solutions);
    expect(solutions).toHaveAttribute("aria-expanded", "true");

    await user.keyboard("{Escape}");
    expect(solutions).toHaveAttribute("aria-expanded", "false");
  });

  it("hamburger opens and closes the mobile nav", async () => {
    const user = userEvent.setup();
    renderSiteHeader();
    const toggle = screen.getByRole("button", { name: "Open menu" });

    expect(
      screen.queryByRole("navigation", { name: "Menu" }),
    ).not.toBeInTheDocument();

    await user.click(toggle);
    expect(
      screen.getByRole("navigation", { name: "Menu" }),
    ).toBeInTheDocument();

    await user.click(toggle);
    expect(
      screen.queryByRole("navigation", { name: "Menu" }),
    ).not.toBeInTheDocument();
  });

  it("mobile accordion expands and collapses", async () => {
    const user = userEvent.setup();
    renderSiteHeader();
    await user.click(screen.getByRole("button", { name: "Open menu" }));

    const mobileNav = screen.getByRole("navigation", { name: "Menu" });
    const solutionsBtn = within(mobileNav).getByRole("button", {
      name: /^use cases$/i,
    });

    expect(
      within(mobileNav).queryByText("Reach your homelab"),
    ).not.toBeInTheDocument();

    await user.click(solutionsBtn);
    expect(
      within(mobileNav).getByText("Reach your homelab"),
    ).toBeInTheDocument();

    await user.click(solutionsBtn);
    expect(
      within(mobileNav).queryByText("Reach your homelab"),
    ).not.toBeInTheDocument();
  });
});

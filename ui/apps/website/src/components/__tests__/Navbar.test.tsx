import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, it, expect } from "vitest";
import { Navbar } from "@/components/Navbar";
import { routes } from "@/routes";

function renderNavbar() {
  return render(<Navbar />);
}

function nav() {
  return screen.getByRole("navigation", { name: "Main" });
}

describe("Navbar", () => {
  it.each(["Pricing", "Docs"])("renders %s as a top-level link", (label) => {
    renderNavbar();
    expect(
      within(nav()).getByRole("link", { name: label }),
    ).toBeInTheDocument();
  });

  it.each(["Product", "Use cases"])(
    "renders %s as a dropdown trigger",
    (label) => {
      renderNavbar();
      expect(
        within(nav()).getByRole("button", { name: new RegExp(label, "i") }),
      ).toBeInTheDocument();
    },
  );

  it.each([
    {
      dropdown: "Product",
      items: ["Connect", "Control", "Record", "Automate"],
    },
    {
      dropdown: "Use cases",
      items: [
        "Connect device fleets",
        "Reach services behind a device",
        "Put a device's web interface on a URL",
        "Connect AI agents to your fleet",
        "Reach your homelab",
      ],
    },
  ])("shows $dropdown items when open", async ({ dropdown, items }) => {
    const user = userEvent.setup();
    renderNavbar();

    await user.click(
      within(nav()).getByRole("button", { name: new RegExp(dropdown, "i") }),
    );

    for (const label of items) {
      expect(screen.getByText(label)).toBeInTheDocument();
    }
  });

  it("every internal href resolves to a known route", async () => {
    const user = userEvent.setup();
    const routePaths = new Set(routes.map((r) => r.path));
    const hrefs = new Set<string>();

    for (const dropdown of ["Product", "Use cases"] as const) {
      const { unmount } = renderNavbar();

      await user.click(
        within(nav()).getByRole("button", { name: new RegExp(dropdown, "i") }),
      );

      for (const a of screen.getAllByRole("link")) {
        const href = a.getAttribute("href");
        if (href) hrefs.add(href);
      }

      unmount();
    }

    const deadLinks = [...hrefs]
      .filter((href) => href.startsWith("/"))
      .filter((href) => !routePaths.has(href.split("#")[0]));

    expect(deadLinks, `Dead nav links: ${deadLinks.join(", ")}`).toHaveLength(
      0,
    );
  });
});

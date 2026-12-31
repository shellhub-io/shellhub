import { render, screen } from "@testing-library/react";
import { describe, it, expect } from "vitest";
import { Footer } from "../components/Footer";

const useCasesColumn = {
  title: "Use cases",
  links: [
    { label: "Homelab", href: "/use-cases#homelab" },
    { label: "Docs", href: "https://docs.shellhub.io" },
  ],
};

describe("Footer", () => {
  describe("app=website (default)", () => {
    it("opens website links in place", () => {
      render(<Footer />);
      const link = screen.getByRole("link", { name: "Features" });
      expect(link).not.toHaveAttribute("target");
    });

    it("renders docs link as external", () => {
      render(<Footer />);
      const link = screen.getByRole("link", { name: "Documentation" });
      expect(link).toHaveAttribute("target", "_blank");
      expect(link).toHaveAttribute("rel", "noopener noreferrer");
    });
  });

  describe("app=docs", () => {
    it("renders website links as external", () => {
      render(<Footer app="docs" />);
      const link = screen.getByRole("link", { name: "Features" });
      expect(link).toHaveAttribute("target", "_blank");
    });

    it("opens docs link in place", () => {
      render(<Footer app="docs" />);
      const link = screen.getByRole("link", { name: "Documentation" });
      expect(link).not.toHaveAttribute("target");
    });
  });

  it.each([
    ["GitHub", "https://github.com/shellhub-io/shellhub"],
    ["LinkedIn", "https://www.linkedin.com/company/shellhub-ssh"],
    ["YouTube", "https://www.youtube.com/@shellhub-io"],
  ])("renders the %s social link as external", (name, href) => {
    render(<Footer />);
    const link = screen.getByRole("link", { name });
    expect(link).toHaveAttribute("href", href);
    expect(link).toHaveAttribute("target", "_blank");
    expect(link).toHaveAttribute("rel", "noopener noreferrer");
  });

  it("opens a relative column link in place and an absolute one in a new tab", () => {
    render(<Footer columns={[useCasesColumn]} />);

    const homelab = screen.getByRole("link", { name: "Homelab" });
    expect(homelab).not.toHaveAttribute("target");
    expect(screen.getByRole("link", { name: "Docs" })).toHaveAttribute(
      "target",
      "_blank",
    );
  });

  it("renders the given columns in place of the default ones", () => {
    render(<Footer columns={[useCasesColumn]} />);

    expect(screen.getByRole("link", { name: "Homelab" })).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: "Features" }),
    ).not.toBeInTheDocument();
  });

  it("renders the given tagline under the logo", () => {
    render(<Footer tagline="An SSH gateway." />);
    expect(screen.getByText("An SSH gateway.")).toBeInTheDocument();
  });

  it("credits the company that provides ShellHub, linked to its site, with the current year", () => {
    render(<Footer />);
    const company = screen.getByRole("link", {
      name: "O.S. Systems Software LTDA",
    });
    expect(company).toHaveAttribute("href", "https://ossystems.tech");
    expect(screen.getByRole("contentinfo")).toHaveTextContent(
      `© ${new Date().getFullYear()} O.S. Systems Software LTDA. All rights reserved.`,
    );
  });
});

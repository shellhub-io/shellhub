import { render, screen } from "@testing-library/react";
import { describe, it, expect } from "vitest";
import { Section } from "@/components";

describe("Section", () => {
  it("spreads id and className onto the outer element only", () => {
    render(
      <Section id="my-section" className="custom-outer" aria-label="Outer">
        content
      </Section>,
    );
    const outer = screen.getByLabelText("Outer");
    expect(outer).toHaveAttribute("id", "my-section");
    expect(outer).toHaveClass("custom-outer");
  });

  it("renders inner container with containerClassName", () => {
    render(
      <Section aria-label="Outer" containerClassName="custom-inner">
        content
      </Section>,
    );
    expect(screen.getByLabelText("Outer")).not.toHaveClass("custom-inner");
    expect(screen.getByText("content")).toHaveClass("custom-inner");
  });

  it("containerClassName='max-w-3xl' overrides max-w-7xl via cn-merge", () => {
    render(
      <Section aria-label="Outer" containerClassName="max-w-3xl">
        content
      </Section>,
    );
    const inner = screen.getByText("content");
    expect(inner).toHaveClass("max-w-3xl");
    expect(inner).not.toHaveClass("max-w-7xl");
  });

  it("container={false} removes inner wrapper", () => {
    render(
      <Section aria-label="Outer" container={false}>
        content
      </Section>,
    );
    expect(screen.getByText("content")).toBe(screen.getByLabelText("Outer"));
  });

  it("container={false} makes containerClassName inert (not applied anywhere)", () => {
    render(
      <Section
        aria-label="Outer"
        container={false}
        containerClassName="should-not-appear"
      >
        content
      </Section>,
    );
    const outer = screen.getByLabelText("Outer");
    expect(outer.innerHTML).not.toContain("should-not-appear");
  });

  it("container={false} makes centered inert (text-center not applied)", () => {
    render(
      <Section aria-label="Outer" container={false} centered>
        content
      </Section>,
    );
    const outer = screen.getByLabelText("Outer");
    expect(outer).not.toHaveClass("text-center");
    expect(outer.innerHTML).not.toContain("text-center");
  });

  it("bordered={false} removes border-t class from outer element", () => {
    render(
      <Section aria-label="Outer" bordered={false}>
        content
      </Section>,
    );
    const outer = screen.getByLabelText("Outer");
    expect(outer).not.toHaveClass("border-t");
  });

  it("bordered defaults to true and applies border-t border-border", () => {
    render(<Section aria-label="Outer">content</Section>);
    const outer = screen.getByLabelText("Outer");
    expect(outer).toHaveClass("border-t");
    expect(outer).toHaveClass("border-border");
  });

  it("background='surface' adds bg-surface to outer element", () => {
    render(
      <Section aria-label="Outer" background="surface">
        content
      </Section>,
    );
    const outer = screen.getByLabelText("Outer");
    expect(outer).toHaveClass("bg-surface");
  });

  it("background='none' does not add bg-surface", () => {
    render(
      <Section aria-label="Outer" background="none">
        content
      </Section>,
    );
    const outer = screen.getByLabelText("Outer");
    expect(outer).not.toHaveClass("bg-surface");
  });

  it("polymorphic as='div' renders a <div> element", () => {
    render(
      <Section as="div" aria-label="Outer">
        content
      </Section>,
    );
    const outer = screen.getByLabelText("Outer");
    expect(outer.tagName.toLowerCase()).toBe("div");
  });

  it("renders as <section> by default", () => {
    render(<Section aria-label="Outer">content</Section>);
    const outer = screen.getByLabelText("Outer");
    expect(outer.tagName.toLowerCase()).toBe("section");
  });

  it("centered adds text-center to the inner container", () => {
    render(
      <Section aria-label="Outer" centered>
        content
      </Section>,
    );
    expect(screen.getByText("content")).toHaveClass("text-center");
  });

  it("padding='lg' applies py-24 (default)", () => {
    render(<Section aria-label="Outer">content</Section>);
    const outer = screen.getByLabelText("Outer");
    expect(outer).toHaveClass("py-24");
  });

  it("padding='md' applies py-12", () => {
    render(
      <Section aria-label="Outer" padding="md">
        content
      </Section>,
    );
    const outer = screen.getByLabelText("Outer");
    expect(outer).toHaveClass("py-12");
  });

  it("padding='none' applies no py- class", () => {
    render(
      <Section aria-label="Outer" padding="none">
        content
      </Section>,
    );
    const outer = screen.getByLabelText("Outer");
    expect(outer).not.toHaveClass("py-24");
    expect(outer).not.toHaveClass("py-12");
  });
});

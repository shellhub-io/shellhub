import { render, screen } from "@testing-library/react";
import { describe, it, expect } from "vitest";
import { Button } from "../primitives/Button";

describe("Button — variants", () => {
  it("variant=primary renders primary classes", () => {
    render(<Button variant="primary">Click</Button>);
    const el = screen.getByRole("button", { name: "Click" });
    expect(el.className).toContain("bg-primary");
    expect(el.className).toContain("text-white");
  });

  it("variant=secondary renders secondary classes", () => {
    render(<Button variant="secondary">Click</Button>);
    const el = screen.getByRole("button", { name: "Click" });
    expect(el.className).toContain("bg-surface");
    expect(el.className).toContain("border");
    expect(el.className).toContain("border-border");
    expect(el.className).toContain("text-text-primary");
  });

  it("variant=ghost renders ghost classes", () => {
    render(<Button variant="ghost">Click</Button>);
    const el = screen.getByRole("button", { name: "Click" });
    expect(el.className).toContain("bg-transparent");
    expect(el.className).toContain("text-text-secondary");
  });

  it("variant=destructive renders destructive classes", () => {
    render(<Button variant="destructive">Click</Button>);
    const el = screen.getByRole("button", { name: "Click" });
    expect(el.className).toContain("bg-accent-red");
    expect(el.className).toContain("text-white");
  });

  it("variant=dangerSoft renders soft danger classes", () => {
    render(<Button variant="dangerSoft">Click</Button>);
    const el = screen.getByRole("button", { name: "Click" });
    expect(el.className).toContain("bg-accent-red/10");
    expect(el.className).toContain("text-accent-red");
    expect(el.className).toContain("border");
    expect(el.className).toContain("border-accent-red/20");
  });

  it("variant=success renders success classes", () => {
    render(<Button variant="success">Click</Button>);
    const el = screen.getByRole("button", { name: "Click" });
    expect(el.className).toContain("bg-accent-green");
    expect(el.className).toContain("text-white");
  });

  it("variant=warning renders warning classes", () => {
    render(<Button variant="warning">Click</Button>);
    const el = screen.getByRole("button", { name: "Click" });
    expect(el.className).toContain("bg-accent-yellow");
    expect(el.className).toContain("text-background");
  });

  it("variant=outline renders outline classes", () => {
    render(<Button variant="outline">Click</Button>);
    const el = screen.getByRole("button", { name: "Click" });
    expect(el.className).toContain("bg-surface");
    expect(el.className).toContain("border-border");
    expect(el.className).toContain("text-text-secondary");
  });
});

describe("Button — sizes", () => {
  it("size=sm has correct padding, text, radius", () => {
    render(<Button size="sm">X</Button>);
    const el = screen.getByRole("button", { name: "X" });
    expect(el.className).toContain("px-3");
    expect(el.className).toContain("py-1.5");
    expect(el.className).toContain("text-xs");
    expect(el.className).toContain("rounded-md");
  });

  it("size=md (default) has correct padding, text, radius", () => {
    render(<Button>X</Button>);
    const el = screen.getByRole("button", { name: "X" });
    expect(el.className).toContain("px-4");
    expect(el.className).toContain("py-2");
    expect(el.className).toContain("text-sm");
    expect(el.className).toContain("rounded-lg");
  });

  it("size=lg has correct padding, text, radius", () => {
    render(<Button size="lg">X</Button>);
    const el = screen.getByRole("button", { name: "X" });
    expect(el.className).toContain("px-5");
    expect(el.className).toContain("py-2.5");
    expect(el.className).toContain("text-base");
    expect(el.className).toContain("rounded-lg");
  });
});

describe("Button — base classes", () => {
  it("includes focus-visible:ring-2", () => {
    render(<Button>X</Button>);
    expect(screen.getByRole("button", { name: "X" }).className).toContain(
      "focus-visible:ring-2",
    );
  });

  it("includes focus-visible:ring-offset-background", () => {
    render(<Button>X</Button>);
    expect(screen.getByRole("button", { name: "X" }).className).toContain(
      "focus-visible:ring-offset-background",
    );
  });
});

describe("Button — native type attribute", () => {
  it("defaults to type=button", () => {
    render(<Button>X</Button>);
    expect(screen.getByRole("button", { name: "X" })).toHaveAttribute(
      "type",
      "button",
    );
  });

  it("type=submit passes through", () => {
    render(<Button type="submit">X</Button>);
    expect(screen.getByRole("button", { name: "X" })).toHaveAttribute(
      "type",
      "submit",
    );
  });
});

describe("Button — glow", () => {
  it("glow=true adds shadow and scale classes on the button", () => {
    render(<Button glow>X</Button>);
    const el = screen.getByRole("button", { name: "X" });
    expect(el.className).toContain("shadow");
    expect(el.className).toContain("scale");
  });

  it("glow=true does NOT render a shimmer overlay span", () => {
    render(<Button glow>X</Button>);
    const btn = screen.getByRole("button", { name: "X" });
    // eslint-disable-next-line testing-library/no-node-access -- a shimmer overlay would be a decorative span with no role or name, so only its class finds it
    const shimmer = btn.querySelector("[class*='translate-x']");
    expect(shimmer).toBeNull();
  });

  it("glow=false (default) does NOT add shadow/scale classes", () => {
    render(<Button>X</Button>);
    const el = screen.getByRole("button", { name: "X" });
    expect(el.className).not.toContain("shadow-primary");
    expect(el.className).not.toContain("scale-[1.02]");
  });
});

describe("Button — loading", () => {
  it("loading=true renders a Spinner inside the button", () => {
    render(<Button loading>Save</Button>);
    const btn = screen.getByRole("button", { name: "Save" });
    // eslint-disable-next-line testing-library/no-node-access -- the spinner is aria-hidden, so no query reaches it
    const spinner = btn.querySelector("[class*='animate-spin']");
    expect(spinner).not.toBeNull();
  });

  it("loading=true sets disabled attribute", () => {
    render(<Button loading>Save</Button>);
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
  });

  it("loading=true sets aria-busy=true", () => {
    render(<Button loading>Save</Button>);
    expect(screen.getByRole("button", { name: "Save" })).toHaveAttribute(
      "aria-busy",
      "true",
    );
  });

  it("loading=true with icon: spinner replaces the icon", () => {
    const Icon = () => (
      <svg>
        <title>icon</title>
      </svg>
    );
    render(
      <Button loading icon={<Icon />}>
        Save
      </Button>,
    );
    expect(screen.queryByTitle("icon")).toBeNull();
    const btn = screen.getByRole("button", { name: "Save" });
    // eslint-disable-next-line testing-library/no-node-access -- the spinner is aria-hidden, so no query reaches it
    const spinner = btn.querySelector("[class*='animate-spin']");
    expect(spinner).not.toBeNull();
  });
});

describe("Button — as=a (anchor)", () => {
  it("renders an <a> element", () => {
    render(
      <Button as="a" href="/foo">
        Link
      </Button>,
    );
    expect(screen.getByRole("link", { name: "Link" }).tagName).toBe("A");
  });

  it("forwards href, target, rel", () => {
    render(
      <Button as="a" href="/foo" target="_blank" rel="noopener noreferrer">
        Link
      </Button>,
    );
    const el = screen.getByRole("link", { name: "Link" });
    expect(el).toHaveAttribute("href", "/foo");
    expect(el).toHaveAttribute("target", "_blank");
    expect(el).toHaveAttribute("rel", "noopener noreferrer");
  });

  it("does not emit type attribute for anchor", () => {
    render(
      <Button as="a" href="/foo">
        Link
      </Button>,
    );
    expect(screen.getByRole("link", { name: "Link" })).not.toHaveAttribute(
      "type",
    );
  });

  it("does not emit disabled attribute for anchor", () => {
    render(
      <Button as="a" href="/foo" loading>
        Link
      </Button>,
    );
    expect(screen.getByRole("link", { name: "Link" })).not.toHaveAttribute(
      "disabled",
    );
  });

  it("when loading, anchor gets aria-disabled=true and pointer-events-none", () => {
    render(
      <Button as="a" href="/foo" loading>
        Link
      </Button>,
    );
    const el = screen.getByRole("link", { name: "Link" });
    expect(el).toHaveAttribute("aria-disabled", "true");
    expect(el.className).toContain("pointer-events-none");
  });
});

describe("Button — className override", () => {
  it("merges className via cn (custom class is present)", () => {
    render(<Button className="my-custom-class">X</Button>);
    expect(screen.getByRole("button", { name: "X" }).className).toContain(
      "my-custom-class",
    );
  });

  it("className is applied last so it can override built-in classes", () => {
    render(<Button className="rounded-full">X</Button>);
    const cls = screen.getByRole("button", { name: "X" }).className;
    expect(cls).toContain("rounded-full");
    expect(cls).not.toContain("rounded-lg");
  });
});

describe("Button — icon / iconRight", () => {
  it("icon prop renders a leading icon before children", () => {
    render(<Button icon={<span>leading</span>}>label</Button>);
    const btn = screen.getByRole("button", { name: /label/ });
    const leading = screen.getByText("leading");
    expect(btn.contains(leading)).toBe(true);
    const children = Array.from(btn.childNodes);
    const leadingIdx = children.findIndex((n) => n.contains(leading));
    const textIdx = children.findIndex((n) => n.textContent?.includes("label"));
    expect(leadingIdx).toBeLessThan(textIdx);
  });

  it("iconRight prop renders a trailing icon after children", () => {
    render(<Button iconRight={<span>trailing</span>}>label</Button>);
    const btn = screen.getByRole("button", { name: /label/ });
    const trailing = screen.getByText("trailing");
    expect(btn.contains(trailing)).toBe(true);
    const children = Array.from(btn.childNodes);
    const trailingIdx = children.findIndex((n) => n.contains(trailing));
    const textIdx = children.findIndex((n) => n.textContent?.includes("label"));
    expect(trailingIdx).toBeGreaterThan(textIdx);
  });
});

describe("Button — fullWidth", () => {
  it("fullWidth=true adds w-full class", () => {
    render(<Button fullWidth>X</Button>);
    expect(screen.getByRole("button", { name: "X" }).className).toContain(
      "w-full",
    );
  });

  it("fullWidth=false (default) does NOT add w-full", () => {
    render(<Button>X</Button>);
    expect(screen.getByRole("button", { name: "X" }).className).not.toContain(
      "w-full",
    );
  });
});

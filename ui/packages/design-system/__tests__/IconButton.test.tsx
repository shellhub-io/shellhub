import { render, screen } from "@testing-library/react";
import { describe, it, expect } from "vitest";
import { IconButton } from "../primitives/IconButton";

describe("IconButton — aria-label", () => {
  it("forwards aria-label to the underlying element", () => {
    render(<IconButton aria-label="Close dialog">X</IconButton>);
    expect(
      screen.getByRole("button", { name: "Close dialog" }),
    ).toBeInTheDocument();
  });
});

describe("IconButton — base classes", () => {
  it("includes inline-flex items-center justify-center shrink-0", () => {
    render(<IconButton>X</IconButton>);
    const el = screen.getByRole("button", { name: "X" });
    expect(el.className).toContain("inline-flex");
    expect(el.className).toContain("items-center");
    expect(el.className).toContain("justify-center");
    expect(el.className).toContain("shrink-0");
  });

  it("includes default bg and text color classes", () => {
    render(<IconButton>X</IconButton>);
    const el = screen.getByRole("button", { name: "X" });
    expect(el.className).toContain("bg-transparent");
    expect(el.className).toContain("text-text-muted");
  });

  it("includes shared transition, selection, focus, and disabled classes", () => {
    render(<IconButton>X</IconButton>);
    const el = screen.getByRole("button", { name: "X" });
    expect(el.className).toContain("transition-all");
    expect(el.className).toContain("duration-150");
    expect(el.className).toContain("select-none");
    expect(el.className).toContain("focus-visible:outline-none");
    expect(el.className).toContain("focus-visible:ring-2");
    expect(el.className).toContain("focus-visible:ring-offset-2");
    expect(el.className).toContain("focus-visible:ring-offset-background");
    expect(el.className).toContain("focus-visible:ring-primary");
    expect(el.className).toContain("disabled:opacity-50");
    expect(el.className).toContain("disabled:cursor-not-allowed");
  });
});

describe("IconButton — sizes", () => {
  it("size=sm adds p-1 rounded", () => {
    render(<IconButton size="sm">X</IconButton>);
    const el = screen.getByRole("button", { name: "X" });
    expect(el.className).toContain("p-1");
    expect(el.className).toContain("rounded");
  });

  it("size=sm does NOT add rounded-md or rounded-lg (just rounded)", () => {
    render(<IconButton size="sm">X</IconButton>);
    const cls = screen.getByRole("button", { name: "X" }).className;
    const hasRounded = /\brounded\b/.test(cls);
    const hasRoundedMd = /\brounded-md\b/.test(cls);
    const hasRoundedLg = /\brounded-lg\b/.test(cls);
    expect(hasRounded).toBe(true);
    expect(hasRoundedMd).toBe(false);
    expect(hasRoundedLg).toBe(false);
  });

  it("size=md (default) adds p-1.5 rounded-md", () => {
    render(<IconButton>X</IconButton>);
    const el = screen.getByRole("button", { name: "X" });
    expect(el.className).toContain("p-1.5");
    expect(el.className).toContain("rounded-md");
  });

  it("size=lg adds w-8 h-8 rounded-lg", () => {
    render(<IconButton size="lg">X</IconButton>);
    const el = screen.getByRole("button", { name: "X" });
    expect(el.className).toContain("w-8");
    expect(el.className).toContain("h-8");
    expect(el.className).toContain("rounded-lg");
  });
});

describe("IconButton — variants", () => {
  it("variant=ghost (default) adds ghost classes", () => {
    render(<IconButton>X</IconButton>);
    const el = screen.getByRole("button", { name: "X" });
    expect(el.className).toContain("hover:text-text-primary");
    expect(el.className).toContain("hover:bg-hover-subtle");
  });

  it("variant=primary adds subtle muted-to-blue classes (row edit convention)", () => {
    render(<IconButton variant="primary">X</IconButton>);
    const el = screen.getByRole("button", { name: "X" });
    expect(el.className).toContain("hover:text-primary");
    expect(el.className).toContain("hover:bg-primary/10");
  });

  it("variant=danger adds subtle muted-to-red classes (row delete convention)", () => {
    render(<IconButton variant="danger">X</IconButton>);
    const el = screen.getByRole("button", { name: "X" });
    expect(el.className).toContain("hover:text-accent-red");
    expect(el.className).toContain("hover:bg-accent-red/10");
    expect(el.className).toContain("focus-visible:ring-accent-red");
    expect(el.className).not.toContain("focus-visible:ring-primary");
  });

  it("variant=filled adds filled primary classes (prominent button convention)", () => {
    render(<IconButton variant="filled">X</IconButton>);
    const el = screen.getByRole("button", { name: "X" });
    expect(el.className).toContain("bg-primary");
    expect(el.className).toContain("text-white");
    expect(el.className).toContain("hover:bg-primary/90");
    expect(el.className).not.toContain("bg-transparent");
    expect(el.className).not.toContain("text-text-muted");
  });
});

describe("IconButton — as=a (anchor)", () => {
  it("renders an <a> element", () => {
    render(
      <IconButton as="a" href="/foo">
        X
      </IconButton>,
    );
    expect(screen.getByRole("link", { name: "X" }).tagName).toBe("A");
  });

  it("forwards href", () => {
    render(
      <IconButton as="a" href="/foo">
        X
      </IconButton>,
    );
    expect(screen.getByRole("link", { name: "X" })).toHaveAttribute(
      "href",
      "/foo",
    );
  });

  it("does not emit type attribute for anchor", () => {
    render(
      <IconButton as="a" href="/foo">
        X
      </IconButton>,
    );
    expect(screen.getByRole("link", { name: "X" })).not.toHaveAttribute("type");
  });

  it("does not emit disabled attribute for anchor", () => {
    render(
      <IconButton as="a" href="/foo" loading aria-label="Close">
        X
      </IconButton>,
    );
    expect(screen.getByRole("link", { name: "Close" })).not.toHaveAttribute(
      "disabled",
    );
  });

  it("when loading, anchor gets aria-disabled=true and pointer-events-none", () => {
    render(
      <IconButton as="a" href="/foo" loading aria-label="Close">
        X
      </IconButton>,
    );
    const el = screen.getByRole("link", { name: "Close" });
    expect(el).toHaveAttribute("aria-disabled", "true");
    expect(el.className).toContain("pointer-events-none");
  });
});

describe("IconButton — as={Link} (React Router Link-like)", () => {
  it("renders a component passed as `as` and forwards to prop", () => {
    const FakeLink = ({
      to,
      children,
      ...rest
    }: {
      to: string;
      children?: React.ReactNode;
      [key: string]: unknown;
    }) => (
      <a href={to} {...rest}>
        {children}
      </a>
    );

    render(
      <IconButton as={FakeLink} to="/dashboard">
        X
      </IconButton>,
    );
    const el = screen.getByRole("link", { name: "X" });
    expect(el.tagName).toBe("A");
    expect(el).toHaveAttribute("href", "/dashboard");
  });
});

describe("IconButton — native type attribute", () => {
  it("defaults to type=button", () => {
    render(<IconButton>X</IconButton>);
    expect(screen.getByRole("button", { name: "X" })).toHaveAttribute(
      "type",
      "button",
    );
  });

  it("type=submit passes through", () => {
    render(<IconButton type="submit">X</IconButton>);
    expect(screen.getByRole("button", { name: "X" })).toHaveAttribute(
      "type",
      "submit",
    );
  });
});

describe("IconButton — disabled", () => {
  it("disabled prop makes the button disabled", () => {
    render(<IconButton disabled>X</IconButton>);
    expect(screen.getByRole("button", { name: "X" })).toBeDisabled();
  });
});

describe("IconButton — disabled prop interaction", () => {
  it("loading=true with disabled=false still produces a disabled button", () => {
    render(
      <IconButton loading disabled={false} aria-label="x">
        X
      </IconButton>,
    );
    expect(screen.getByRole("button", { name: "x" })).toBeDisabled();
  });
});

describe("IconButton — loading", () => {
  it("loading=true renders a Spinner inside the button", () => {
    render(
      <IconButton loading aria-label="Close">
        X
      </IconButton>,
    );
    const btn = screen.getByRole("button", { name: "Close" });
    // eslint-disable-next-line testing-library/no-node-access -- the spinner is aria-hidden, so no query reaches it
    const spinner = btn.querySelector("[class*='animate-spin']");
    expect(spinner).not.toBeNull();
  });

  it("loading=true sets disabled attribute on native button", () => {
    render(
      <IconButton loading aria-label="Close">
        X
      </IconButton>,
    );
    expect(screen.getByRole("button", { name: "Close" })).toBeDisabled();
  });

  it("loading=true sets aria-busy=true", () => {
    render(
      <IconButton loading aria-label="Close">
        X
      </IconButton>,
    );
    expect(screen.getByRole("button", { name: "Close" })).toHaveAttribute(
      "aria-busy",
      "true",
    );
  });

  it("variant=filled loading uses onPrimary spinner tone (white border classes)", () => {
    render(
      <IconButton variant="filled" loading aria-label="x">
        X
      </IconButton>,
    );
    const btn = screen.getByRole("button", { name: "x" });
    // eslint-disable-next-line testing-library/no-node-access -- the spinner is aria-hidden, so no query reaches it
    const spinner = btn.querySelector("[class*='animate-spin']");
    expect(spinner).not.toBeNull();
    expect(spinner!.className).toContain("border-white/30");
    expect(spinner!.className).toContain("border-t-white");
  });

  it("non-filled loading variant uses onSurface spinner tone (primary border classes)", () => {
    render(
      <IconButton variant="primary" loading aria-label="x">
        X
      </IconButton>,
    );
    const btn = screen.getByRole("button", { name: "x" });
    // eslint-disable-next-line testing-library/no-node-access -- the spinner is aria-hidden, so no query reaches it
    const spinner = btn.querySelector("[class*='animate-spin']");
    expect(spinner).not.toBeNull();
    expect(spinner!.className).toContain("border-primary/30");
    expect(spinner!.className).toContain("border-t-primary");
  });
});

describe("IconButton — className override", () => {
  it("merges custom className", () => {
    render(<IconButton className="my-custom-class">X</IconButton>);
    expect(screen.getByRole("button", { name: "X" }).className).toContain(
      "my-custom-class",
    );
  });
});

describe("IconButton — exported from primitives/index", () => {
  it("is exported from the primitives barrel", async () => {
    const mod = await import("../primitives/index");
    expect(mod.IconButton).toBeDefined();
  });
});

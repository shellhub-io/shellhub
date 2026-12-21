import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, it, expect, vi } from "vitest";
import { Callout } from "../primitives/Callout";

describe("Callout — semantic roles", () => {
  it("error variant uses role=alert and aria-live=assertive", () => {
    render(<Callout variant="error">Error</Callout>);
    const el = screen.getByRole("alert");
    expect(el).toHaveAttribute("aria-live", "assertive");
  });

  it("warning variant uses role=alert and aria-live=assertive", () => {
    render(<Callout variant="warning">Warning</Callout>);
    const el = screen.getByRole("alert");
    expect(el).toHaveAttribute("aria-live", "assertive");
  });

  it("success variant uses role=status and aria-live=polite", () => {
    render(<Callout variant="success">Success</Callout>);
    const el = screen.getByRole("status");
    expect(el).toHaveAttribute("aria-live", "polite");
  });

  it("info variant uses role=status and aria-live=polite", () => {
    render(<Callout variant="info">Info</Callout>);
    const el = screen.getByRole("status");
    expect(el).toHaveAttribute("aria-live", "polite");
  });
});

describe("Callout — content rendering", () => {
  it("renders plain string children", () => {
    render(<Callout variant="error">Something went wrong</Callout>);
    expect(screen.getByText("Something went wrong")).toBeInTheDocument();
  });

  it("renders ReactNode children with nested elements", () => {
    render(
      <Callout variant="error">
        <span>
          Error: <strong>field required</strong>
        </span>
      </Callout>,
    );
    expect(screen.getByText(/field required/)).toBeInTheDocument();
  });
});

describe("Callout — dismiss behavior", () => {
  it("does not render a dismiss button when onDismiss is not provided", () => {
    render(<Callout variant="error">Error</Callout>);
    expect(
      screen.queryByRole("button", { name: /dismiss/i }),
    ).not.toBeInTheDocument();
  });

  it("calls onDismiss when the dismiss button is clicked", async () => {
    const user = userEvent.setup();
    const onDismiss = vi.fn();
    render(
      <Callout variant="error" onDismiss={onDismiss}>
        Error
      </Callout>,
    );
    await user.click(screen.getByRole("button", { name: "Dismiss" }));
    expect(onDismiss).toHaveBeenCalledOnce();
  });

  it("dismiss button has type=button to avoid form submission", () => {
    render(
      <Callout variant="error" onDismiss={() => {}}>
        Error
      </Callout>,
    );
    const btn = screen.getByRole("button", { name: "Dismiss" });
    expect(btn).toHaveAttribute("type", "button");
  });
});

describe("Callout — className pass-through", () => {
  it("appends extra className to the root element", () => {
    render(
      <Callout variant="error" className="mb-4">
        Error
      </Callout>,
    );
    expect(screen.getByRole("alert").className).toContain("mb-4");
  });

  it("preserves built-in classes when className is provided", () => {
    render(
      <Callout variant="error" className="mb-4">
        Error
      </Callout>,
    );
    expect(screen.getByRole("alert").className).toContain("rounded-md");
  });
});

describe("Callout — semantic typeface", () => {
  it.each([
    ["error", "alert"],
    ["success", "status"],
    ["warning", "alert"],
    ["info", "status"],
  ] as const)(
    "applies font-sans and not font-mono on the %s root",
    (variant, role) => {
      render(<Callout variant={variant}>Body</Callout>);
      const cls = screen.getByRole(role).className;
      expect(cls).toContain("font-sans");
      expect(cls).not.toContain("font-mono");
    },
  );
});

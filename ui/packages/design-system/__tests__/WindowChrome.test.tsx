import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import { WindowChrome } from "../primitives/WindowChrome";

describe("WindowChrome — title", () => {
  it("shows title text", () => {
    render(<WindowChrome title="My Terminal" />);
    expect(screen.getByText("My Terminal")).toBeInTheDocument();
  });
});

describe("WindowChrome — titleBarSlot", () => {
  it("renders titleBarSlot content", () => {
    render(
      <WindowChrome titleBarSlot={<button type="button">Copy</button>} />,
    );
    expect(screen.getByRole("button", { name: "Copy" })).toBeInTheDocument();
  });
});

describe("WindowChrome — children", () => {
  it("renders children inside the body", () => {
    render(
      <WindowChrome>
        <span data-testid="body-child">content</span>
      </WindowChrome>,
    );
    expect(screen.getByTestId("body-child")).toBeInTheDocument();
  });
});

describe("WindowChrome — exported from primitives/index", () => {
  it("is exported as a callable component from the primitives barrel", async () => {
    const mod = await import("../primitives/index");
    expect(mod.WindowChrome).toBeDefined();
    expect(typeof mod.WindowChrome).toBe("function");
  });
});

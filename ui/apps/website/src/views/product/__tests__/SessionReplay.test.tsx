import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { SessionReplay } from "../SessionReplay";

const reducedMotion = (matches: boolean) =>
  vi.stubGlobal(
    "matchMedia",
    vi.fn(() => ({
      matches,
      addEventListener: () => {},
      removeEventListener: () => {},
    })),
  );

describe("SessionReplay under reduced motion", () => {
  beforeEach(() => reducedMotion(true));

  it("shows the finished session, paused, until the reader plays it", () => {
    render(<SessionReplay />);

    expect(screen.getByRole("button", { name: "Play" })).toBeInTheDocument();
    expect(screen.getByText(/00:15 \/ 00:15/)).toBeInTheDocument();
  });

  it("moves to the position the slider is dragged to, and stays paused", () => {
    render(<SessionReplay />);

    // eslint-disable-next-line testing-library/prefer-user-event -- userEvent cannot move a range input
    fireEvent.change(
      screen.getByRole("slider", { name: "Position in the recording" }),
      { target: { value: "2" } },
    );

    expect(screen.getByText(/00:02 \/ 00:15/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Play" })).toBeInTheDocument();
  });
});

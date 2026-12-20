import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { CloudCalculator } from "../CloudCalculator";

const setDevices = (n: number) =>
  // eslint-disable-next-line testing-library/prefer-user-event -- userEvent cannot move a range input
  fireEvent.change(screen.getByRole("slider", { name: "Devices" }), {
    target: { value: String(n) },
  });

describe("CloudCalculator", () => {
  it.each([
    [1, "Free"],
    [3, "Free"],
    [4, "$3.00"],
    [10, "$20.55"],
    [50, "$133.05"],
    [100, "$261.25"],
    [200, "$481.80"],
  ])(
    "prices %i devices at %s a month, as shellhub.io does",
    (devices, price) => {
      render(<CloudCalculator />);
      setDevices(devices);
      expect(screen.getByText(price)).toBeInTheDocument();
    },
  );

  it("prices the same fleet in the chosen currency", async () => {
    const user = userEvent.setup();
    render(<CloudCalculator />);
    setDevices(10);
    await user.click(screen.getByRole("radio", { name: "BRL" }));
    expect(screen.getByText("R$41.10")).toBeInTheDocument();
  });
});

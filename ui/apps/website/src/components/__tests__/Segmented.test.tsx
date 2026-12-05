import { useState } from "react";
import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Segmented } from "@/components/Segmented";

const OPTIONS = [
  { value: "usd", label: "USD" },
  { value: "brl", label: "BRL" },
  { value: "inr", label: "INR" },
] as const;

function Currency() {
  const [value, setValue] = useState<"usd" | "brl" | "inr">("usd");
  return (
    <Segmented
      label="Currency"
      options={OPTIONS}
      value={value}
      onChange={setValue}
    />
  );
}

const checked = () =>
  screen.getAllByRole("radio", { checked: true }).map((r) => r.textContent);

describe("Segmented", () => {
  it("chooses the option that is clicked", async () => {
    const user = userEvent.setup();
    render(<Currency />);
    await user.click(screen.getByRole("radio", { name: "BRL" }));
    expect(checked()).toEqual(["BRL"]);
  });

  it("tabs only to the chosen option and moves the choice with the arrow keys", async () => {
    const user = userEvent.setup();
    render(<Currency />);
    await user.tab();
    expect(screen.getByRole("radio", { name: "USD" })).toHaveFocus();

    await user.keyboard("{ArrowRight}");
    expect(checked()).toEqual(["BRL"]);
    expect(screen.getByRole("radio", { name: "BRL" })).toHaveFocus();

    await user.keyboard("{ArrowLeft}{ArrowLeft}");
    expect(checked()).toEqual(["INR"]);
  });
});

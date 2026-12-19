import { describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import RadioGroupField from "@/components/common/fields/RadioGroupField";
import RadioPill from "@/components/common/fields/RadioPill";
import RadioSegment from "@/components/common/fields/RadioSegment";

describe.each([
  {
    name: "RadioPill",
    Option: RadioPill,
    ownClass: "inline-flex",
    otherClass: "flex-1",
  },
  {
    name: "RadioSegment",
    Option: RadioSegment,
    ownClass: "flex-1",
    otherClass: "inline-flex",
  },
])("$name", ({ Option, ownClass, otherClass }) => {
  it("checks the option that matches the group value", () => {
    render(
      <RadioGroupField label="Mode" value="list" onChange={vi.fn()}>
        <Option value="list" label="List" />
        <Option value="grid" label="Grid" />
      </RadioGroupField>,
    );

    expect(screen.getByRole("radio", { name: "List" })).toBeChecked();
    expect(screen.getByRole("radio", { name: "Grid" })).not.toBeChecked();
  });

  it("reports the value of the option a click targets", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();

    render(
      <RadioGroupField label="Mode" value="list" onChange={onChange}>
        <Option value="list" label="List" />
        <Option value="grid" label="Grid" />
      </RadioGroupField>,
    );

    await user.click(screen.getByRole("radio", { name: "Grid" }));

    expect(onChange).toHaveBeenCalledWith("grid");
  });

  it.each(["pill", "segment"])(
    "keeps its own look when a caller spreads a stray variant=%s",
    (variant) => {
      const stray = { variant } as unknown as Record<string, never>;

      render(
        <RadioGroupField label="Mode" value="list" onChange={vi.fn()}>
          <Option value="list" label="List" {...stray} />
        </RadioGroupField>,
      );

      const label = screen
        .getByRole("radio", { name: "List" })
        .closest("label");
      expect(label).toHaveClass(ownClass);
      expect(label).not.toHaveClass(otherClass);
    },
  );
});

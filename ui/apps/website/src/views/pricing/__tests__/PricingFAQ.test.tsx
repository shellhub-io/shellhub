import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { LocaleProvider } from "@/components/Locale";
import { PricingFAQ } from "../PricingFAQ";

describe("PricingFAQ", () => {
  it("states the first and last Cloud rates in dollars", () => {
    render(<PricingFAQ />);

    expect(
      screen.getByText(
        /fourth device costs \$3\.00 a month.*\$2\.02.*above 185/,
      ),
    ).toBeInTheDocument();
  });

  it("states them in reais on a Portuguese page", () => {
    render(
      <LocaleProvider value="pt-BR">
        <PricingFAQ />
      </LocaleProvider>,
    );

    expect(
      screen.getByText(/quarto dispositivo custa R\$6,00.*R\$4,04.*185/),
    ).toBeInTheDocument();
  });
});

import { render, screen } from "@testing-library/react";
import { Route, Routes } from "react-router-dom";
import { describe, expect, it } from "vitest";
import { createTestWrapper } from "@/tests/wrapper";
import CliDone from "../CliDone";

function renderPage(query: string) {
  return render(
    <Routes>
      <Route path="/cli/done" element={<CliDone />} />
    </Routes>,
    { wrapper: createTestWrapper({ initialEntries: [`/cli/done?${query}`] }) },
  );
}

describe("CliDone", () => {
  it.each([
    ["", /signed in/i],
    ["refused=1", /another server/i],
    ["declined=1", /you declined/i],
  ])("tells the person where the command stands for %j", (query, heading) => {
    renderPage(query);

    expect(screen.getByRole("heading", { name: heading })).toBeInTheDocument();
  });

  it("sends the person back to the terminal once the command took over", () => {
    renderPage("");

    expect(screen.getByText(/return to your terminal/i)).toBeInTheDocument();
  });
});

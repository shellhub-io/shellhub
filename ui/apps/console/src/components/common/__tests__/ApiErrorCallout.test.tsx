import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import ApiErrorCallout from "../ApiErrorCallout";

describe("ApiErrorCallout", () => {
  it.each([null, undefined])("renders nothing for %s", (error) => {
    const { container } = render(<ApiErrorCallout error={error} />);
    expect(container).toBeEmptyDOMElement();
  });

  it("shows the generic message for a value that is not an SDK error", () => {
    render(<ApiErrorCallout error={new Error("boom")} />);
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Something went wrong. Please try again.",
    );
  });
});

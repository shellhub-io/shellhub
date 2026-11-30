import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import ExpirationField from "../ExpirationField";

function Field() {
  const [expiresIn, setExpiresIn] = useState("30");
  return (
    <ExpirationField expiresIn={expiresIn} onExpiresInChange={setExpiresIn} />
  );
}

describe("ExpirationField", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("shows the day the user picked when the field stays open past midnight", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date(2026, 0, 10, 23, 0));
    render(<Field />);

    vi.setSystemTime(new Date(2026, 0, 11, 1, 0));
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: /Feb 9, 2026/ }));
    await user.click(
      screen.getByRole("button", { name: /February 20th, 2026/ }),
    );

    expect(
      screen.getByRole("button", { name: /Feb 20, 2026/ }),
    ).toBeInTheDocument();
  });
});

import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import { StatusBadge } from "../StatusBadge";

const answer = (overallStatus: object, status = 200) =>
  vi.fn(() => Promise.resolve(Response.json({ overallStatus }, { status })));

beforeEach(() => {
  sessionStorage.clear();
});

describe("StatusBadge", () => {
  it.each([
    [
      { name: "Operational", isOperationalState: true },
      "All systems operational",
    ],
    [{ name: "Degraded", isOperationalState: false }, "Some systems degraded"],
    [{ name: "Offline", isOperationalState: false }, "Some systems offline"],
  ])("shows %o as %s", async (status, label) => {
    vi.stubGlobal("fetch", answer(status));
    render(<StatusBadge />);

    const link = await screen.findByRole("link", { name: label });
    expect(link).toHaveAttribute("href", "https://status.shellhub.io");
  });

  it("asks the status page once a minute and reuses the answer in between", async () => {
    const fetch = answer({ name: "Operational", isOperationalState: true });
    vi.stubGlobal("fetch", fetch);
    const now = vi.spyOn(Date, "now").mockReturnValue(1_000_000);

    const first = render(<StatusBadge />);
    await screen.findByRole("link", { name: "All systems operational" });
    first.unmount();

    now.mockReturnValue(1_000_000 + 59_000);
    const second = render(<StatusBadge />);
    await screen.findByRole("link", { name: "All systems operational" });
    expect(fetch).toHaveBeenCalledTimes(1);
    second.unmount();

    now.mockReturnValue(1_000_000 + 61_000);
    render(<StatusBadge />);
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2));
    now.mockRestore();
  });

  it("stays neutral when the status page answers with an error", async () => {
    const fetch = answer({ name: "Offline", isOperationalState: false }, 503);
    vi.stubGlobal("fetch", fetch);
    render(<StatusBadge />);

    await waitFor(() => expect(fetch).toHaveBeenCalled());
    await act(async () => {
      await fetch.mock.results[0]?.value;
    });

    expect(
      screen.getByRole("link", { name: "System status" }),
    ).toBeInTheDocument();
    expect(screen.queryByText("Some systems offline")).toBeNull();
  });
});

import { describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import { CommunityCard } from "../CommunityCard";

describe("CommunityCard", () => {
  it("shows the repository's star count when GitHub answers", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(() => Promise.resolve(Response.json({ stargazers_count: 12345 }))),
    );
    render(<CommunityCard />);

    expect(
      await screen.findByRole("link", { name: /12\.3k stars/ }),
    ).toHaveAttribute("href", "https://github.com/shellhub-io/shellhub");
  });

  it("reads plain GitHub when the API answers with an error", async () => {
    const fetch = vi.fn(() =>
      Promise.resolve(Response.json({ stargazers_count: 5 }, { status: 503 })),
    );
    vi.stubGlobal("fetch", fetch);
    render(<CommunityCard />);

    await waitFor(() => expect(fetch).toHaveBeenCalled());
    await act(async () => {
      await fetch.mock.results[0]?.value;
    });

    expect(screen.getByRole("link", { name: /^GitHub$/ })).toBeInTheDocument();
    expect(screen.queryByText(/stars/)).not.toBeInTheDocument();
  });
});

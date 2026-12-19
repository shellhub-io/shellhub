import { describe, it, expect, beforeEach } from "vitest";
import { render, screen } from "@testing-library/react";
import { createTestWrapper } from "@/tests/wrapper";
import { useSignOutStore } from "@/stores/signOutStore";
import { useAuthStore } from "@/stores/authStore";
import App from "../App";

describe("App", () => {
  beforeEach(() => {
    useAuthStore.getState().logout();
    useSignOutStore.setState({ offer: null, returnTo: null });
  });

  it("asks about the provider sign-out on a page reached signed out", async () => {
    render(<App />, {
      wrapper: createTestWrapper({ initialEntries: ["/accept-invite"] }),
    });

    useSignOutStore
      .getState()
      .ask(
        { provider: "Acme Corp", url: "https://idp.example.com/logout" },
        "/accept-invite",
      );

    expect(
      await screen.findByText("Sign out of ShellHub?"),
    ).toBeInTheDocument();
    expect(
      screen.getByLabelText(/also sign out of acme corp in this browser/i),
    ).not.toBeChecked();
  });
});

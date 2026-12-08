import { describe, it, expect, beforeEach } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { useAuthStore } from "@/stores/authStore";
import { useSignOutStore } from "@/stores/signOutStore";
import ProtectedRoute from "../ProtectedRoute";

beforeEach(() => {
  useAuthStore.setState({
    token: null,
    user: null,
    userId: null,
    email: null,
    tenant: null,
    role: null,
    name: null,
  });
  useSignOutStore.setState({ offer: null });
});

function renderWithRouter(
  token: string | null,
  page = <div>secret content</div>,
) {
  useAuthStore.setState({ token });

  return render(
    <MemoryRouter initialEntries={["/protected"]}>
      <Routes>
        <Route element={<ProtectedRoute />}>
          <Route path="/protected" element={page} />
        </Route>
        <Route path="/login" element={<div>login page</div>} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("ProtectedRoute", () => {
  it("renders child route when token exists", () => {
    renderWithRouter("valid-token");
    expect(screen.getByText("secret content")).toBeInTheDocument();
  });

  it("redirects to /login when no token", () => {
    renderWithRouter(null);
    expect(screen.queryByText("secret content")).not.toBeInTheDocument();
    expect(screen.getByText("login page")).toBeInTheDocument();
  });

  it("asks about the provider sign-out on a page outside the console layout", async () => {
    renderWithRouter(
      "valid-token",
      <button
        type="button"
        onClick={() =>
          useSignOutStore.getState().ask({
            provider: "Acme Corp",
            url: "https://idp.example.com/logout",
          })
        }
      >
        Logout
      </button>,
    );

    await userEvent.setup().click(screen.getByRole("button", { name: "Logout" }));

    expect(await screen.findByText("Sign out of ShellHub?")).toBeInTheDocument();
    expect(
      screen.getByLabelText(/also sign out of acme corp in this browser/i),
    ).not.toBeChecked();
  });
});

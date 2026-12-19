import { describe, it, expect, beforeEach } from "vitest";
import { render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { useAuthStore } from "@/stores/authStore";
import { CurrentUrl } from "@/tests/CurrentUrl";
import { EXPIRED_JWT, VALID_JWT } from "@/tests/seedAuthStore";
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
});

function renderWithRouter(token: string | null, entry = "/protected") {
  useAuthStore.setState({ token });

  return render(
    <MemoryRouter initialEntries={[entry]}>
      <Routes>
        <Route element={<ProtectedRoute />}>
          <Route path="/" element={<div>secret content</div>} />
          <Route path="/protected" element={<div>secret content</div>} />
        </Route>
        <Route path="/login" element={<CurrentUrl />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("ProtectedRoute", () => {
  it("renders child route when token exists", () => {
    renderWithRouter(VALID_JWT);
    expect(screen.getByText("secret content")).toBeInTheDocument();
  });

  it("sends a visitor without a token to sign in and back to the page they asked for", () => {
    renderWithRouter(null, "/protected?tab=keys");
    expect(screen.queryByText("secret content")).not.toBeInTheDocument();
    expect(screen.getByRole("status", { name: "URL" })).toHaveTextContent(
      `/login?redirect=${encodeURIComponent("/protected?tab=keys")}`,
    );
  });

  it("sends a visitor whose stored token expired to sign in and back", () => {
    renderWithRouter(EXPIRED_JWT, "/protected");
    expect(screen.queryByText("secret content")).not.toBeInTheDocument();
    expect(screen.getByRole("status", { name: "URL" })).toHaveTextContent(
      `/login?redirect=${encodeURIComponent("/protected")}`,
    );
  });

  it("gives the root no return path, so the sign-in lands where it would on its own", () => {
    renderWithRouter(null, "/");
    expect(screen.getByRole("status", { name: "URL" })).toHaveTextContent(
      /\/login$/,
    );
  });
});

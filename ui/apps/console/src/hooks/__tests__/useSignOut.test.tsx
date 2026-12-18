import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Route, Routes, useLocation } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { server } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import { jwtExpiringAt, seedAuthStore, VALID_JWT } from "@/tests/seedAuthStore";
import { useSignOutStore } from "@/stores/signOutStore";
import { SIGN_IN_RETURN_KEY } from "@/utils/navigation";
import SignOutHost from "@/components/layout/SignOutHost";
import ProtectedRoute from "@/components/common/ProtectedRoute";
import { CurrentUrl, SignOutHandedOver } from "@/tests/CurrentUrl";
import { useAuthStore } from "@/stores/authStore";
import { useSignOut } from "../useSignOut";

const RETURN_TO = "/accept-invite?invite=abc&tenant-id=t1";

function SwitchAccount() {
  const { signOut } = useSignOut(RETURN_TO);
  const location = useLocation();
  return (
    <>
      <button type="button" onClick={signOut}>
        Switch account
      </button>
      <div data-testid="location">{location.pathname + location.search}</div>
    </>
  );
}

function renderSwitch() {
  return render(
    <>
      <SwitchAccount />
      <SignOutHost />
    </>,
    { wrapper: createTestWrapper({ initialEntries: ["/accept-invite"] }) },
  );
}

describe("useSignOut with a page to return to", () => {
  beforeEach(() => {
    useSignOutStore.setState({ offer: null, returnTo: null });
    sessionStorage.removeItem(SIGN_IN_RETURN_KEY);
  });

  it("sends the sign-in back to the page", async () => {
    const user = userEvent.setup();
    seedAuthStore({ providerSignIn: false });
    renderSwitch();

    await user.click(screen.getByRole("button", { name: "Switch account" }));

    await waitFor(() =>
      expect(screen.getByTestId("location")).toHaveTextContent(
        `/login?redirect=${encodeURIComponent(RETURN_TO)}`,
      ),
    );
  });

  it("offers a provider session the provider's sign-out, keeping the page for after it", async () => {
    const originalLocation = window.location;
    Object.defineProperty(window, "location", {
      writable: true,
      value: { ...originalLocation, assign: vi.fn() },
    });

    try {
      const user = userEvent.setup();
      seedAuthStore({ providerSignIn: true });
      server.use(
        http.get("*/api/auth/sign-out", () =>
          HttpResponse.json({
            provider: "Acme Corp",
            url: "http://idp.test/logout",
          }),
        ),
      );
      renderSwitch();

      await user.click(screen.getByRole("button", { name: "Switch account" }));
      await user.click(
        await screen.findByRole("checkbox", {
          name: /also sign out of acme corp/i,
        }),
      );
      await user.click(screen.getByRole("button", { name: "Sign out" }));

      expect(window.location.assign).toHaveBeenCalledWith(
        "http://idp.test/logout",
      );
      expect(sessionStorage.getItem(SIGN_IN_RETURN_KEY)).toBe(RETURN_TO);
    } finally {
      Object.defineProperty(window, "location", {
        writable: true,
        value: originalLocation,
      });
    }
  });
});

function SignOutButton() {
  const { signOut } = useSignOut();
  return (
    <button type="button" onClick={signOut}>
      Sign out
    </button>
  );
}

describe("useSignOut from a page behind the sign-in", () => {
  it("lands on the sign-in page with no way back to the page it left", async () => {
    const user = userEvent.setup();
    seedAuthStore({ providerSignIn: false });
    render(
      <Routes>
        <Route element={<ProtectedRoute />}>
          <Route path="/secure-vault" element={<SignOutButton />} />
        </Route>
        <Route path="/login" element={<CurrentUrl />} />
      </Routes>,
      { wrapper: createTestWrapper({ initialEntries: ["/secure-vault"] }) },
    );

    await user.click(screen.getByRole("button", { name: "Sign out" }));

    expect(
      await screen.findByRole("status", { name: "URL" }),
    ).toHaveTextContent(/^\/login$/);
  });
});

describe("useSignOut ends the session on the server", () => {
  const SESSION_TOKEN = jwtExpiringAt(9999999999, { sid: "session-1" });

  function renderSignOut() {
    render(
      <Routes>
        <Route element={<ProtectedRoute />}>
          <Route path="/secure-vault" element={<SignOutButton />} />
        </Route>
        <Route
          path="/login"
          element={
            <>
              <CurrentUrl />
              <SignOutHandedOver />
            </>
          }
        />
      </Routes>,
      { wrapper: createTestWrapper({ initialEntries: ["/secure-vault"] }) },
    );
  }

  it("deletes the session the token names, with the token it was signed in with", async () => {
    const user = userEvent.setup();
    seedAuthStore({ providerSignIn: false, token: SESSION_TOKEN });
    const ended: { id: string; authorization: string | null }[] = [];
    server.use(
      http.delete("*/api/users/sessions/:id", ({ params, request }) => {
        ended.push({
          id: String(params.id),
          authorization: request.headers.get("Authorization"),
        });
        return new HttpResponse(null, { status: 200 });
      }),
    );
    renderSignOut();

    await user.click(screen.getByRole("button", { name: "Sign out" }));

    await waitFor(() =>
      expect(ended).toEqual([
        { id: "session-1", authorization: `Bearer ${SESSION_TOKEN}` },
      ]),
    );
    expect(
      await screen.findByRole("status", { name: "URL" }),
    ).toHaveTextContent(/^\/login$/);
  });

  it("signs the browser out when the server cannot end the session", async () => {
    const user = userEvent.setup();
    seedAuthStore({ providerSignIn: false, token: SESSION_TOKEN });
    const ended: string[] = [];
    server.use(
      http.delete("*/api/users/sessions/:id", ({ params }) => {
        ended.push(String(params.id));
        return HttpResponse.json({ message: "internal" }, { status: 500 });
      }),
    );
    renderSignOut();

    await user.click(screen.getByRole("button", { name: "Sign out" }));

    expect(
      await screen.findByRole("status", { name: "URL" }),
    ).toHaveTextContent(/^\/login$/);
    expect(
      screen.getByRole("status", { name: "Sign-out handed over" }),
    ).toHaveTextContent("true");
    await waitFor(() => expect(ended).toEqual(["session-1"]));
  });

  it("ends the session before leaving for the provider's sign-out, even when the server fails", async () => {
    const originalLocation = window.location;
    const assign = vi.fn();
    Object.defineProperty(window, "location", {
      writable: true,
      value: { ...originalLocation, assign },
    });

    try {
      const user = userEvent.setup();
      seedAuthStore({ providerSignIn: true, token: SESSION_TOKEN });
      const ended: { id: string; authorization: string | null }[] = [];
      server.use(
        http.get("*/api/auth/sign-out", () =>
          HttpResponse.json({
            provider: "Acme Corp",
            url: "http://idp.test/logout",
          }),
        ),
        http.delete("*/api/users/sessions/:id", ({ params, request }) => {
          ended.push({
            id: String(params.id),
            authorization: request.headers.get("Authorization"),
          });
          return HttpResponse.json({ message: "internal" }, { status: 500 });
        }),
      );
      renderSwitch();

      await user.click(screen.getByRole("button", { name: "Switch account" }));
      await user.click(
        await screen.findByRole("checkbox", {
          name: /also sign out of acme corp/i,
        }),
      );
      await user.click(screen.getByRole("button", { name: "Sign out" }));

      expect(assign).toHaveBeenCalledWith("http://idp.test/logout");
      expect(useAuthStore.getState().token).toBeNull();
      await waitFor(() =>
        expect(ended).toEqual([
          { id: "session-1", authorization: `Bearer ${SESSION_TOKEN}` },
        ]),
      );
    } finally {
      Object.defineProperty(window, "location", {
        writable: true,
        value: originalLocation,
      });
    }
  });

  it("sends nothing for a token that names no session", async () => {
    const user = userEvent.setup();
    seedAuthStore({ providerSignIn: false, token: VALID_JWT });
    let calls = 0;
    server.use(
      http.delete("*/api/users/sessions/:id", () => {
        calls++;
        return new HttpResponse(null, { status: 200 });
      }),
    );
    renderSignOut();

    await user.click(screen.getByRole("button", { name: "Sign out" }));

    expect(
      await screen.findByRole("status", { name: "URL" }),
    ).toHaveTextContent(/^\/login$/);
    expect(calls).toBe(0);
  });
});

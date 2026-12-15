import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { http, HttpResponse } from "msw";
import { server } from "@/tests/msw";
import { useAuthStore } from "@/stores/authStore";
import {
  PENDING_DEVICE_CODE_KEY,
  SAML_SIGN_IN_RETURN_KEY,
  SIGN_IN_RETURN_KEY,
  clearPendingSsoLink,
  hasPendingDeviceCode,
  setPendingDeviceCode,
} from "@/utils/navigation";
import { mockInfo, mockUserAuth } from "@/tests/factories";
import { EXPIRED_JWT, VALID_JWT, jwtExpiringAt } from "@/tests/seedAuthStore";
import { simulateBrowserTranslation } from "@/tests/simulateBrowserTranslation";
import { setEdition } from "@/tests/edition";
import { createTestWrapper } from "@/tests/wrapper";
import { signUpsPushed, withTagManager } from "@/tests/tagManager";
import Login from "../Login";

const mockNavigate = vi.hoisted(() => vi.fn());

vi.mock("react-router-dom", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-router-dom")>();
  return { ...actual, useNavigate: () => mockNavigate };
});

function renderLogin(path = "/") {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <Login />
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
}

async function fillAndSubmit(
  username = "admin",
  password = "secret",
  user = userEvent.setup(),
) {
  await user.type(screen.getByLabelText(/username/i), username);
  await user.tab();
  await user.type(screen.getByLabelText(/^password$/i), password);
  await user.tab();
  await user.click(screen.getByRole("button", { name: /sign in/i }));
}

function setLoginError(status: number, headers?: Record<string, string>) {
  server.use(
    http.post("*/api/login", () => HttpResponse.json({}, { status, headers })),
  );
}

describe("Login", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    setEdition("community");
    localStorage.removeItem(PENDING_DEVICE_CODE_KEY);
    useAuthStore.setState({
      token: null,
      user: null,
      userId: null,
      email: null,
      username: null,
      recoveryEmail: null,
      tenant: null,
      role: null,
      name: null,
    });
    server.use(
      http.post("*/api/login", () =>
        HttpResponse.json(mockUserAuth({ token: "jwt" })),
      ),
      http.get("*/info", () =>
        HttpResponse.json(
          mockInfo({ authentication: { local: true, saml: false } }),
        ),
      ),
      http.get("*/api/user/saml/auth", () =>
        HttpResponse.json({ url: "https://idp.example.com/sso" }),
      ),
      http.get("*/api/auth/connectors", () => HttpResponse.json([])),
      http.post("*/api/auth/switch-account", () =>
        HttpResponse.json({ url: "http://idp.test/logout" }),
      ),
    );
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  describe("form rendering", () => {
    it("shows a field error on the username field after blur when empty", async () => {
      const user = userEvent.setup();
      renderLogin();

      await user.type(screen.getByLabelText(/username/i), "admin");
      await user.clear(screen.getByLabelText(/username/i));
      await user.tab();

      await waitFor(() =>
        expect(screen.getByText(/is required/i)).toBeInTheDocument(),
      );
    });

    it("disables the submit button when username or password is empty", async () => {
      const user = userEvent.setup();
      renderLogin();

      const submitButton = screen.getByRole("button", { name: /sign in/i });
      expect(submitButton).toBeDisabled();

      await user.type(screen.getByLabelText(/username/i), "admin");
      await user.tab();
      expect(submitButton).toBeDisabled();

      await user.type(screen.getByLabelText(/^password$/i), "secret");
      await user.tab();
      await waitFor(() => expect(submitButton).toBeEnabled());

      await user.clear(screen.getByLabelText(/username/i));
      await user.tab();
      await waitFor(() => expect(submitButton).toBeDisabled());
    });
  });

  describe("successful login", () => {
    it("navigates to /dashboard on success", async () => {
      renderLogin();
      await fillAndSubmit();

      expect(mockNavigate).toHaveBeenCalledWith("/dashboard");
    });
  });

  describe("loading state", () => {
    it("shows Authenticating... and marks the button busy while the request is in flight", async () => {
      let resolveHandler!: () => void;
      server.use(
        http.post(
          "*/api/login",
          () =>
            new Promise<Response>((resolve) => {
              resolveHandler = () => resolve(HttpResponse.json(mockUserAuth()));
            }),
        ),
      );

      renderLogin();
      await userEvent.type(screen.getByLabelText(/username/i), "admin");
      await userEvent.tab();
      await userEvent.type(screen.getByLabelText(/^password$/i), "secret");
      await userEvent.tab();

      const clickPromise = userEvent.click(
        screen.getByRole("button", { name: /sign in/i }),
      );

      await waitFor(() =>
        expect(screen.getByText(/authenticating/i)).toBeInTheDocument(),
      );
      const button = screen.getByRole("button", { name: /authenticating/i });
      expect(button).toBeDisabled();
      expect(button).toHaveAttribute("aria-busy", "true");

      await waitFor(() => expect(resolveHandler).toBeTypeOf("function"));
      resolveHandler();
      await clickPromise;
      await waitFor(() =>
        expect(mockNavigate).toHaveBeenCalledWith("/dashboard"),
      );
    });
  });

  describe("error handling", () => {
    it("shows invalid credentials error on 401", async () => {
      setLoginError(401);

      renderLogin();
      await fillAndSubmit();

      expect(
        await screen.findByText(/invalid login credentials/i),
      ).toBeInTheDocument();
      expect(mockNavigate).not.toHaveBeenCalled();
    });

    it("redirects to confirm-account with the trimmed username on 403, asking for a fresh code", async () => {
      setLoginError(403);

      renderLogin();
      await fillAndSubmit("  admin  ", "secret");

      expect(mockNavigate).toHaveBeenCalledWith(
        "/confirm-account?identifier=admin",
        { state: { sendCode: true } },
      );
    });

    it("shows rate-limit error on 429", async () => {
      const epoch = Math.floor(Date.now() / 1000) + 60;
      setLoginError(429, { "x-account-lockout": String(epoch) });

      renderLogin();
      await fillAndSubmit();

      expect(
        await screen.findByText(/too many failed login attempts/i),
      ).toBeInTheDocument();
      expect(mockNavigate).not.toHaveBeenCalled();
    });

    it("shows generic server error on unexpected status codes", async () => {
      setLoginError(500);

      renderLogin();
      await fillAndSubmit();

      expect(
        await screen.findByText(/something went wrong on our end/i),
      ).toBeInTheDocument();
      expect(mockNavigate).not.toHaveBeenCalled();
    });

    it("shows generic error on network errors", async () => {
      server.use(http.post("*/api/login", () => HttpResponse.error()));

      renderLogin();
      await fillAndSubmit();

      expect(
        await screen.findByText(/something went wrong\./i),
      ).toBeInTheDocument();
      expect(mockNavigate).not.toHaveBeenCalled();
    });

    it("clears the error when a new submit is attempted", async () => {
      let callCount = 0;
      server.use(
        http.post("*/api/login", () => {
          callCount++;
          if (callCount === 1) {
            return HttpResponse.json({}, { status: 401 });
          }
          return HttpResponse.json(mockUserAuth({ token: "jwt" }));
        }),
      );

      const user = userEvent.setup();
      renderLogin();

      await fillAndSubmit("admin", "wrong", user);
      expect(
        await screen.findByText(/invalid login credentials/i),
      ).toBeInTheDocument();

      await user.click(screen.getByRole("button", { name: /sign in/i }));
      expect(
        screen.queryByText(/invalid login credentials/i),
      ).not.toBeInTheDocument();
    });
  });

  describe("429 countdown", () => {
    it("shows the remaining lockout time before the first one-second tick", async () => {
      const epoch = Math.floor(Date.now() / 1000) + 30;
      setLoginError(429, { "x-account-lockout": String(epoch) });

      renderLogin();
      await fillAndSubmit();

      expect(
        await screen.findByText(/too many failed login attempts/i),
      ).toBeInTheDocument();
      expect(
        await screen.findByText(/\d+ seconds/, {}, { timeout: 500 }),
      ).toBeInTheDocument();
    });

    it("allows a successful retry after the server deadline expires", async () => {
      vi.useFakeTimers({ shouldAdvanceTime: true });
      const epoch = Math.floor(Date.now() / 1000) + 60;
      setLoginError(429, { "x-account-lockout": String(epoch) });
      renderLogin();
      await fillAndSubmit();
      await screen.findByText(/too many failed login attempts/i);

      await act(() => vi.advanceTimersByTimeAsync(61_000));

      expect(
        screen.getByText(/your timeout has finished/i),
      ).toBeInTheDocument();
      expect(
        screen.queryByText(/too many failed login attempts/i),
      ).not.toBeInTheDocument();
      server.use(
        http.post("*/api/login", () =>
          HttpResponse.json(mockUserAuth({ token: "jwt" })),
        ),
      );
      await userEvent.click(screen.getByRole("button", { name: /sign in/i }));
      expect(mockNavigate).toHaveBeenCalledWith("/dashboard");
    });

    it("shows the lockout without a countdown when the deadline header is missing", async () => {
      vi.useFakeTimers({ shouldAdvanceTime: true });
      setLoginError(429);

      renderLogin();
      await fillAndSubmit();

      await screen.findByText(/too many failed login attempts/i);
      await act(() => vi.advanceTimersByTimeAsync(3000));
      expect(
        screen.queryByText(/your timeout has finished/i),
      ).not.toBeInTheDocument();
      expect(screen.queryByText(/seconds|minutes/i)).not.toBeInTheDocument();
    });
  });

  describe("under a browser-translated DOM", () => {
    it("keeps updating the lockout countdown", async () => {
      const epoch = Math.floor(Date.now() / 1000) + 30;
      setLoginError(429, { "x-account-lockout": String(epoch) });

      const { container } = renderLogin();
      await fillAndSubmit();
      await screen.findByText(/too many failed login attempts/i);
      simulateBrowserTranslation(container);

      await waitFor(
        () => expect(screen.getByText(/seconds/i)).toBeInTheDocument(),
        { timeout: 2000 },
      );
    });
  });

  describe("a token in the URL", () => {
    it.each([
      ["a token from Login as User", `/login?token=${VALID_JWT}`],
      ["a finished SSO sign-in", "/login?sso=complete"],
    ])(
      "signs in with %s over another live session, staying on the page until it does",
      async (_, path) => {
        useAuthStore.setState({
          token: jwtExpiringAt(9999999999, { sub: "admin" }),
        });
        server.use(
          http.post("*/api/user/saml/token", () =>
            HttpResponse.json(mockUserAuth({ token: VALID_JWT })),
          ),
          http.get("*/api/auth/user", () =>
            HttpResponse.json(mockUserAuth({ token: VALID_JWT })),
          ),
        );

        render(
          <MemoryRouter initialEntries={[path]}>
            <Routes>
              <Route path="/login" element={<Login />} />
              <Route path="/" element={<div>home</div>} />
            </Routes>
          </MemoryRouter>,
          { wrapper: createTestWrapper() },
        );

        await waitFor(() =>
          expect(mockNavigate).toHaveBeenCalledWith("/dashboard", {
            replace: true,
          }),
        );
        expect(useAuthStore.getState().token).toBe(VALID_JWT);
        expect(screen.queryByText("home")).not.toBeInTheDocument();
      },
    );
  });

  describe("identity provider buttons", () => {
    function setConnectors(
      connectors: { id: string; type: string; name: string }[],
    ) {
      server.use(
        http.get("*/api/auth/connectors", () => HttpResponse.json(connectors)),
      );
    }

    it("shows one button per configured identity provider", async () => {
      setEdition("enterprise");
      setConnectors([
        { id: "acme-okta", type: "oidc", name: "Acme Okta" },
        { id: "corp-ldap", type: "ldap", name: "Corp Directory" },
      ]);

      renderLogin();

      expect(
        await screen.findByRole("button", { name: /Continue with Acme Okta/i }),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: /Continue with Corp Directory/i }),
      ).toBeInTheDocument();
    });

    it("does not ask for providers on community edition", async () => {
      let asked = false;
      server.use(
        http.get("*/api/auth/connectors", () => {
          asked = true;
          return HttpResponse.json([
            { id: "acme-okta", type: "oidc", name: "Acme Okta" },
          ]);
        }),
      );

      renderLogin();

      await waitFor(() =>
        expect(screen.getByLabelText(/username/i)).toBeInTheDocument(),
      );
      expect(asked).toBe(false);
      expect(
        screen.queryByRole("button", { name: /Continue with/i }),
      ).not.toBeInTheDocument();
    });

    it("starts the sign-in at the provider when its button is clicked", async () => {
      const originalLocation = window.location;
      Object.defineProperty(window, "location", {
        writable: true,
        value: { ...originalLocation, assign: vi.fn() },
      });

      try {
        setEdition("enterprise");
        setConnectors([{ id: "acme okta", type: "oidc", name: "Acme Okta" }]);

        renderLogin();

        await userEvent.click(
          await screen.findByRole("button", {
            name: /Continue with Acme Okta/i,
          }),
        );

        expect(window.location.assign).toHaveBeenCalledWith(
          "/api/auth/sso/acme%20okta",
        );
      } finally {
        Object.defineProperty(window, "location", {
          writable: true,
          value: originalLocation,
        });
      }
    });

    it("keeps the page to return to for the sign-in the provider brings back", async () => {
      const originalLocation = window.location;
      Object.defineProperty(window, "location", {
        writable: true,
        value: { ...originalLocation, assign: vi.fn() },
      });

      try {
        setEdition("enterprise");
        sessionStorage.removeItem(SIGN_IN_RETURN_KEY);
        setConnectors([{ id: "acme", type: "oidc", name: "Acme Okta" }]);

        renderLogin(
          `/login?redirect=${encodeURIComponent("/accept-device?code=ABC")}`,
        );

        await userEvent.click(
          await screen.findByRole("button", {
            name: /Continue with Acme Okta/i,
          }),
        );

        expect(sessionStorage.getItem(SIGN_IN_RETURN_KEY)).toBe(
          "/accept-device?code=ABC",
        );
        expect(window.location.assign).toHaveBeenCalledWith(
          "/api/auth/sso/acme",
        );
      } finally {
        Object.defineProperty(window, "location", {
          writable: true,
          value: originalLocation,
        });
      }
    });

    it("keeps the local form usable when the provider list cannot be read", async () => {
      setEdition("enterprise");
      server.use(
        http.get("*/api/auth/connectors", () =>
          HttpResponse.json({}, { status: 500 }),
        ),
      );

      renderLogin();

      expect(
        await screen.findByRole("button", { name: /sign in/i }),
      ).toBeInTheDocument();
    });

    it("offers whoever a provider link does not belong to another account", async () => {
      const originalLocation = window.location;
      Object.defineProperty(window, "location", {
        writable: true,
        value: { ...originalLocation, assign: vi.fn() },
      });

      try {
        setEdition("enterprise");

        renderLogin("/?sso=link&via=provider");

        await userEvent.click(
          await screen.findByRole("button", {
            name: /not you\? use another account/i,
          }),
        );

        await waitFor(() =>
          expect(window.location.assign).toHaveBeenCalledWith(
            "http://idp.test/logout",
          ),
        );
      } finally {
        Object.defineProperty(window, "location", {
          writable: true,
          value: originalLocation,
        });
      }
    });

    it("takes back the page a switch of accounts started from after the provider's sign-out", async () => {
      setEdition("enterprise");
      sessionStorage.setItem(SIGN_IN_RETURN_KEY, "/accept-device?code=ABC");

      renderLogin("/login?sso=signed_out");

      await waitFor(() =>
        expect(mockNavigate).toHaveBeenCalledWith(
          {
            search: `?sso=signed_out&redirect=${encodeURIComponent("/accept-device?code=ABC")}`,
          },
          { replace: true },
        ),
      );
      expect(sessionStorage.getItem(SIGN_IN_RETURN_KEY)).toBeNull();
    });

    it("takes back the page kept before a provider sign-in that failed", async () => {
      setEdition("enterprise");
      sessionStorage.setItem(SIGN_IN_RETURN_KEY, "/accept-invite?invite=abc");

      renderLogin("/login?sso_error=unavailable");

      await waitFor(() =>
        expect(mockNavigate).toHaveBeenCalledWith(
          {
            search: `?sso_error=unavailable&redirect=${encodeURIComponent("/accept-invite?invite=abc")}`,
          },
          { replace: true },
        ),
      );
    });

    it("leaves a provider's kept page alone when a SAML sign-in fails", async () => {
      setEdition("enterprise");
      sessionStorage.setItem(SIGN_IN_RETURN_KEY, "/accept-invite?invite=abc");
      server.use(
        http.post("*/api/user/saml/token", () =>
          HttpResponse.json({}, { status: 401 }),
        ),
      );

      renderLogin("/login?sso=complete");

      expect(await screen.findByRole("alert")).toBeInTheDocument();
      expect(mockNavigate).not.toHaveBeenCalledWith(
        expect.objectContaining({
          search: expect.stringContaining("redirect="),
        }),
        expect.anything(),
      );
      expect(sessionStorage.getItem(SIGN_IN_RETURN_KEY)).toBe(
        "/accept-invite?invite=abc",
      );
    });

    it("takes back the page kept before switching to another account", async () => {
      setEdition("enterprise");
      sessionStorage.setItem(SIGN_IN_RETURN_KEY, "/accept-invite?invite=abc");

      renderLogin("/login?sso=switched&upstream=kept");

      await waitFor(() =>
        expect(mockNavigate).toHaveBeenCalledWith(
          {
            search: `?sso=switched&upstream=kept&redirect=${encodeURIComponent("/accept-invite?invite=abc")}`,
          },
          { replace: true },
        ),
      );
      expect(sessionStorage.getItem(SIGN_IN_RETURN_KEY)).toBeNull();
    });

    it.each([
      {
        landing: "a provider ShellHub could not sign the browser out of",
        query: "/?sso=switched&upstream=kept",
        text: /sign out of your account at the identity provider/i,
      },
      {
        landing: "an identity the provider sent without a confirmed email",
        query: "/?sso_error=unverified_email",
        text: /did not confirm your email address/i,
      },
      {
        landing:
          "a sign-in started through a provider that is no longer set up",
        query: "/?sso_error=unknown_provider",
        text: /no longer set up/i,
      },
      {
        landing:
          "an email that already belongs to an account signing in another way",
        query: "/?sso_error=email_bound",
        text: /already signs in another way/i,
      },
      {
        landing: "a sign-in the provider sent back from another browser",
        query: "/?sso_error=invalid_state",
        text: /did not start in this browser/i,
      },
    ])("explains $landing", async ({ query, text }) => {
      setEdition("enterprise");

      renderLogin(query);

      expect(await screen.findByText(text)).toBeInTheDocument();
    });
  });

  describe("SSO / SAML button", () => {
    function setInfo(auth: {
      local: boolean;
      saml: boolean;
      saml_name?: string;
    }) {
      server.use(
        http.get("*/info", () =>
          HttpResponse.json(mockInfo({ authentication: auth })),
        ),
      );
    }

    it.each(["community", "cloud"] as const)(
      "does not show SSO button on %s edition",
      async (edition) => {
        setEdition(edition);
        setInfo({ local: true, saml: true });

        renderLogin();

        await waitFor(() =>
          expect(screen.getByLabelText(/username/i)).toBeInTheDocument(),
        );

        expect(screen.queryByTestId("sso-btn")).not.toBeInTheDocument();
      },
    );

    it("does not show SSO button when saml is false", async () => {
      setEdition("enterprise");
      setInfo({ local: true, saml: false });

      renderLogin();

      await waitFor(() =>
        expect(screen.getByLabelText(/username/i)).toBeInTheDocument(),
      );

      expect(screen.queryByTestId("sso-btn")).not.toBeInTheDocument();
    });

    it("shows SSO button on enterprise edition when saml is true", async () => {
      setEdition("enterprise");
      setInfo({ local: true, saml: true });

      renderLogin();

      await waitFor(() =>
        expect(screen.getByTestId("sso-btn")).toBeInTheDocument(),
      );
    });

    it("labels the SSO button with the name the administrator gave SAML", async () => {
      setEdition("enterprise");
      setInfo({ local: true, saml: true, saml_name: "Acme SSO" });

      renderLogin();

      expect(
        await screen.findByRole("button", { name: "Continue with Acme SSO" }),
      ).toBeInTheDocument();
    });

    it("redirects to SSO URL when SSO button is clicked", async () => {
      const originalLocation = window.location;
      Object.defineProperty(window, "location", {
        writable: true,
        value: { ...originalLocation, replace: vi.fn() },
      });

      try {
        setEdition("enterprise");
        setInfo({ local: true, saml: true });

        renderLogin();

        const ssoBtn = await screen.findByTestId("sso-btn");
        await userEvent.click(ssoBtn);

        await waitFor(() =>
          expect(window.location.replace).toHaveBeenCalledWith(
            "https://idp.example.com/sso",
          ),
        );
      } finally {
        Object.defineProperty(window, "location", {
          writable: true,
          value: originalLocation,
        });
      }
    });

    it("keeps the page the sign-in was asked from across the round trip to the IdP", async () => {
      const originalLocation = window.location;
      Object.defineProperty(window, "location", {
        writable: true,
        value: { ...originalLocation, replace: vi.fn() },
      });

      try {
        setEdition("enterprise");
        setInfo({ local: true, saml: true });
        sessionStorage.removeItem(SAML_SIGN_IN_RETURN_KEY);

        renderLogin(
          `/login?redirect=${encodeURIComponent("/authorize/req-1")}`,
        );

        await userEvent.click(await screen.findByTestId("sso-btn"));

        await waitFor(() => expect(window.location.replace).toHaveBeenCalled());
        expect(sessionStorage.getItem(SAML_SIGN_IN_RETURN_KEY)).toBe(
          "/authorize/req-1",
        );
      } finally {
        Object.defineProperty(window, "location", {
          writable: true,
          value: originalLocation,
        });
      }
    });

    it("lands a finished SAML sign-in on the page it was asked from", async () => {
      setEdition("enterprise");
      sessionStorage.setItem(SAML_SIGN_IN_RETURN_KEY, "/authorize/req-1");
      server.use(
        http.post("*/api/user/saml/token", () =>
          HttpResponse.json(mockUserAuth({ token: VALID_JWT })),
        ),
        http.get("*/api/auth/user", () =>
          HttpResponse.json(mockUserAuth({ token: VALID_JWT })),
        ),
      );

      renderLogin("/login?sso=complete");

      await waitFor(() =>
        expect(mockNavigate).toHaveBeenCalledWith("/authorize/req-1", {
          replace: true,
        }),
      );
      expect(sessionStorage.getItem(SAML_SIGN_IN_RETURN_KEY)).toBeNull();
    });

    it("shows error when SSO URL fetch fails", async () => {
      setEdition("enterprise");
      setInfo({ local: true, saml: true });
      server.use(
        http.get("*/api/user/saml/auth", () =>
          HttpResponse.json({}, { status: 500 }),
        ),
      );

      renderLogin();

      const ssoBtn = await screen.findByTestId("sso-btn");
      await userEvent.click(ssoBtn);

      await waitFor(() =>
        expect(
          screen.getByText(/failed to retrieve sso login url/i),
        ).toBeInTheDocument(),
      );
    });

    describe("when the server sends a finished SSO sign-in", () => {
      beforeEach(() => {
        setEdition("enterprise");
        setInfo({ local: true, saml: true });
      });

      afterEach(() => {
        sessionStorage.clear();
      });

      it("collects the session the server kept for this browser and opens the dashboard", async () => {
        const redeemed = vi.fn();
        server.use(
          http.post("*/api/user/saml/token", async ({ request }) => {
            redeemed(await request.text());
            return HttpResponse.json(mockUserAuth({ token: VALID_JWT }));
          }),
          http.get("*/api/auth/user", () =>
            HttpResponse.json(mockUserAuth({ token: VALID_JWT })),
          ),
        );
        renderLogin("/login?sso=complete");

        await waitFor(() =>
          expect(mockNavigate).toHaveBeenCalledWith("/dashboard", {
            replace: true,
          }),
        );
        expect(redeemed).toHaveBeenCalledExactlyOnceWith("");
        expect(useAuthStore.getState().token).toBe(VALID_JWT);
      });

      it("lands a SAML sign-in on the dashboard, ignoring a page a provider sign-in kept", async () => {
        sessionStorage.setItem(SIGN_IN_RETURN_KEY, "/accept-device?code=ABC");
        server.use(
          http.post("*/api/user/saml/token", () =>
            HttpResponse.json(mockUserAuth({ token: VALID_JWT })),
          ),
          http.get("*/api/auth/user", () =>
            HttpResponse.json(mockUserAuth({ token: VALID_JWT })),
          ),
        );
        renderLogin("/login?sso=complete");

        await waitFor(() =>
          expect(mockNavigate).toHaveBeenCalledWith("/dashboard", {
            replace: true,
          }),
        );
      });

      it("shows who a provider sign-in is for and collects it once confirmed", async () => {
        const redeemed = vi.fn();
        server.use(
          http.get("*/api/auth/pending", () =>
            HttpResponse.json({
              name: "Alice Martins",
              email: "alice@acme.test",
              provider: "Acme Corp",
            }),
          ),
          http.post("*/api/auth/redeem", () => {
            redeemed();
            return HttpResponse.json(mockUserAuth({ token: VALID_JWT }));
          }),
          http.get("*/api/auth/user", () =>
            HttpResponse.json(mockUserAuth({ token: VALID_JWT })),
          ),
        );
        renderLogin("/login?sso=complete&via=provider");

        expect(
          await screen.findByText("Continue as Alice Martins?"),
        ).toBeInTheDocument();
        expect(
          screen.getByText("Acme Corp signed you in as alice@acme.test."),
        ).toBeInTheDocument();
        expect(redeemed).not.toHaveBeenCalled();

        await userEvent.click(screen.getByRole("button", { name: "Continue" }));

        await waitFor(() =>
          expect(mockNavigate).toHaveBeenCalledWith("/dashboard", {
            replace: true,
          }),
        );
        expect(redeemed).toHaveBeenCalledOnce();
        expect(useAuthStore.getState().token).toBe(VALID_JWT);
      });

      it("lands a provider sign-in on the page the sign-in page kept", async () => {
        sessionStorage.setItem(SIGN_IN_RETURN_KEY, "/accept-device?code=ABC");
        server.use(
          http.get("*/api/auth/pending", () =>
            HttpResponse.json({
              name: "Alice Martins",
              email: "alice@acme.test",
              provider: "Acme Corp",
            }),
          ),
          http.post("*/api/auth/redeem", () =>
            HttpResponse.json(mockUserAuth({ token: VALID_JWT })),
          ),
          http.get("*/api/auth/user", () =>
            HttpResponse.json(mockUserAuth({ token: VALID_JWT })),
          ),
        );
        renderLogin("/login?sso=complete&via=provider");

        await userEvent.click(
          await screen.findByRole("button", { name: "Continue" }),
        );

        await waitFor(() =>
          expect(mockNavigate).toHaveBeenCalledWith("/accept-device?code=ABC", {
            replace: true,
          }),
        );
        expect(sessionStorage.getItem(SIGN_IN_RETURN_KEY)).toBeNull();
      });

      it("asks a local account with MFA for its code after the provider", async () => {
        server.use(
          http.get("*/api/auth/pending", () =>
            HttpResponse.json({
              name: "Alice Martins",
              email: "alice@acme.test",
              provider: "Acme Corp",
            }),
          ),
          http.post("*/api/auth/redeem", () =>
            HttpResponse.json(
              { message: "unauthorized" },
              { status: 401, headers: { "X-MFA-Token": "mfa-token" } },
            ),
          ),
        );
        renderLogin("/login?sso=complete&via=provider");

        await userEvent.click(
          await screen.findByRole("button", { name: "Continue" }),
        );

        await waitFor(() =>
          expect(mockNavigate).toHaveBeenCalledWith("/mfa-login", {
            replace: true,
          }),
        );
        const { mfaToken, providerSignIn, token, user } =
          useAuthStore.getState();
        expect(mfaToken).toBe("mfa-token");
        expect(providerSignIn).toBe(true);
        expect(user).toBe("alice@acme.test");
        expect(token).toBeNull();
      });

      it("lets whoever a provider sign-in is not for use another account", async () => {
        const originalLocation = window.location;
        Object.defineProperty(window, "location", {
          writable: true,
          value: { ...originalLocation, assign: vi.fn() },
        });

        try {
          const redeemed = vi.fn();
          server.use(
            http.get("*/api/auth/pending", () =>
              HttpResponse.json({
                name: "Alice Martins",
                email: "alice@acme.test",
                provider: "Acme Corp",
              }),
            ),
            http.post("*/api/auth/redeem", () => {
              redeemed();
              return HttpResponse.json(mockUserAuth({ token: VALID_JWT }));
            }),
          );
          renderLogin("/login?sso=complete&via=provider");

          await userEvent.click(
            await screen.findByRole("button", {
              name: /not you\? use another account/i,
            }),
          );

          await waitFor(() =>
            expect(window.location.assign).toHaveBeenCalledWith(
              "http://idp.test/logout",
            ),
          );
          expect(redeemed).not.toHaveBeenCalled();
        } finally {
          Object.defineProperty(window, "location", {
            writable: true,
            value: originalLocation,
          });
        }
      });

      it("asks the server again for a sign-in it already collected in this tab", async () => {
        const redeemed = vi.fn();
        server.use(
          http.post("*/api/user/saml/token", () => {
            redeemed();
            return redeemed.mock.calls.length === 1
              ? HttpResponse.json(mockUserAuth({ token: VALID_JWT }))
              : HttpResponse.json({}, { status: 401 });
          }),
          http.get("*/api/auth/user", () =>
            HttpResponse.json(mockUserAuth({ token: VALID_JWT })),
          ),
        );
        const { unmount } = renderLogin("/login?sso=complete");
        await waitFor(() => expect(mockNavigate).toHaveBeenCalled());
        unmount();
        act(() => useAuthStore.getState().logout());

        renderLogin("/login?sso=complete");

        expect(
          await screen.findByText(/failed to complete the sso sign-in/i),
        ).toBeInTheDocument();
        expect(redeemed).toHaveBeenCalledTimes(2);
        expect(useAuthStore.getState().token).toBeNull();
      });

      it("lets a later IdP-initiated sign-in in the tab restart", async () => {
        const originalLocation = window.location;
        Object.defineProperty(window, "location", {
          writable: true,
          value: { ...originalLocation, replace: vi.fn() },
        });
        server.use(
          http.post("*/api/user/saml/token", () =>
            HttpResponse.json(mockUserAuth({ token: VALID_JWT })),
          ),
          http.get("*/api/auth/user", () =>
            HttpResponse.json(mockUserAuth({ token: VALID_JWT })),
          ),
        );

        try {
          renderLogin("/login?sso=start").unmount();
          const { unmount } = renderLogin("/login?sso=complete");
          await waitFor(() => expect(mockNavigate).toHaveBeenCalled());
          unmount();
          act(() => useAuthStore.getState().logout());

          renderLogin("/login?sso=start");

          await waitFor(() =>
            expect(window.location.replace).toHaveBeenCalledTimes(2),
          );
        } finally {
          Object.defineProperty(window, "location", {
            writable: true,
            value: originalLocation,
          });
        }
      });

      it("shows an error when the sign-in cannot be collected", async () => {
        server.use(
          http.post("*/api/user/saml/token", () =>
            HttpResponse.json({}, { status: 401 }),
          ),
        );

        renderLogin("/login?sso=complete");

        expect(
          await screen.findByText(/failed to complete the sso sign-in/i),
        ).toBeInTheDocument();
        expect(mockNavigate).not.toHaveBeenCalled();
        expect(useAuthStore.getState().token).toBeNull();
      });
    });

    describe("when an SSO sign-in matched an existing account", () => {
      beforeEach(() => {
        setEdition("enterprise");
      });

      afterEach(() => {
        clearPendingSsoLink();
      });

      it("ends the tab's session and sends the account's own sign-in on to confirm the link", async () => {
        useAuthStore.setState({
          token: jwtExpiringAt(9999999999, { sub: "someone-else" }),
        });
        setInfo({ local: true, saml: true });

        renderLogin("/login?sso=link");

        expect(
          await screen.findByText(/sign in to it with its password/i),
        ).toBeInTheDocument();
        expect(useAuthStore.getState().token).toBeNull();

        await waitFor(() =>
          expect(screen.getByLabelText(/username/i)).toBeInTheDocument(),
        );
        await fillAndSubmit();

        await waitFor(() =>
          expect(mockNavigate).toHaveBeenCalledWith("/sso-link"),
        );
      });

      it("drops the landing from the URL, so coming back to it later asks nothing", async () => {
        setInfo({ local: true, saml: true });

        renderLogin("/login?sso=link");

        await waitFor(() =>
          expect(mockNavigate).toHaveBeenCalledWith(
            { search: "" },
            { replace: true },
          ),
        );
        expect(
          screen.getByText(/sign in to it with its password/i),
        ).toBeInTheDocument();
      });

      it("keeps the page a SAML sign-in kept for after the link", async () => {
        sessionStorage.setItem(SAML_SIGN_IN_RETURN_KEY, "/authorize/req-1");
        setInfo({ local: true, saml: true });

        renderLogin("/login?sso=link");

        await waitFor(() =>
          expect(mockNavigate).toHaveBeenCalledWith(
            { search: `?redirect=${encodeURIComponent("/authorize/req-1")}` },
            { replace: true },
          ),
        );
        expect(sessionStorage.getItem(SAML_SIGN_IN_RETURN_KEY)).toBeNull();
      });

      it("says the link needs local sign-in when the instance turned it off", async () => {
        setInfo({ local: false, saml: true });

        renderLogin("/login?sso=link");

        expect(
          await screen.findByText(
            /ask an administrator to turn on local sign-in/i,
          ),
        ).toBeInTheDocument();
        expect(screen.queryByLabelText(/username/i)).not.toBeInTheDocument();
      });
    });

    describe("when the server sends back a sign-in the IdP started", () => {
      const originalLocation = window.location;

      beforeEach(() => {
        Object.defineProperty(window, "location", {
          writable: true,
          value: { ...originalLocation, replace: vi.fn() },
        });
        setEdition("enterprise");
        setInfo({ local: true, saml: true });
      });

      afterEach(() => {
        sessionStorage.clear();
        Object.defineProperty(window, "location", {
          writable: true,
          value: originalLocation,
        });
      });

      it("starts an SSO sign-in of its own", async () => {
        renderLogin("/login?sso=start");

        await waitFor(() =>
          expect(window.location.replace).toHaveBeenCalledWith(
            "https://idp.example.com/sso",
          ),
        );
      });

      it("shows an error instead of starting again when the IdP sends it back a second time", async () => {
        renderLogin("/login?sso=start").unmount();

        renderLogin("/login?sso=start");

        expect(await screen.findByText(/did not request/i)).toBeInTheDocument();
        expect(window.location.replace).toHaveBeenCalledTimes(1);
      });

      it("starts again once the error has been shown", async () => {
        renderLogin("/login?sso=start").unmount();
        const { unmount } = renderLogin("/login?sso=start");
        await screen.findByText(/did not request/i);
        unmount();

        renderLogin("/login?sso=start");

        await waitFor(() =>
          expect(window.location.replace).toHaveBeenCalledTimes(2),
        );
      });

      it("starts again when its previous restart is more than two minutes old", async () => {
        vi.useFakeTimers({ toFake: ["Date"] });
        renderLogin("/login?sso=start").unmount();
        vi.setSystemTime(Date.now() + 3 * 60_000);

        renderLogin("/login?sso=start");

        await waitFor(() =>
          expect(window.location.replace).toHaveBeenCalledTimes(2),
        );
        expect(screen.queryByText(/did not request/i)).not.toBeInTheDocument();
      });

      it("starts again after a restart that could not reach the IdP", async () => {
        server.use(
          http.get(
            "*/api/user/saml/auth",
            () => HttpResponse.json({}, { status: 500 }),
            { once: true },
          ),
        );
        const { unmount } = renderLogin("/login?sso=start");
        await screen.findByText(/failed to retrieve sso login url/i);
        unmount();

        renderLogin("/login?sso=start");

        await waitFor(() =>
          expect(window.location.replace).toHaveBeenCalledWith(
            "https://idp.example.com/sso",
          ),
        );
      });

      it("starts an SSO sign-in over a session whose token expired, and drops that session", async () => {
        useAuthStore.setState({ token: EXPIRED_JWT });

        renderLogin("/login?sso=start");

        await waitFor(() =>
          expect(window.location.replace).toHaveBeenCalledWith(
            "https://idp.example.com/sso",
          ),
        );
        expect(useAuthStore.getState().token).toBeNull();
      });

      it("does not start a sign-in for a user already signed in", async () => {
        useAuthStore.setState({ token: VALID_JWT });

        renderLogin("/login?sso=start");

        await act(async () => {});
        expect(window.location.replace).not.toHaveBeenCalled();
      });
    });

    it("hides the form entirely and shows SSO as the only option when local auth is disabled", async () => {
      setEdition("enterprise");
      setInfo({ local: false, saml: true });

      renderLogin();

      expect(screen.queryByLabelText(/username/i)).not.toBeInTheDocument();
      expect(screen.queryByLabelText(/^password$/i)).not.toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: /sign in/i }),
      ).not.toBeInTheDocument();

      await waitFor(() =>
        expect(screen.getByTestId("sso-btn")).toBeInTheDocument(),
      );
    });
  });

  describe("ways out", () => {
    function setLocalAuth(local: boolean) {
      server.use(
        http.get("*/info", () =>
          HttpResponse.json(
            mockInfo({ authentication: { local, saml: true } }),
          ),
        ),
      );
    }

    beforeEach(() => {
      setEdition("cloud");
    });

    it("offers password recovery next to sign-up when the form is shown", async () => {
      setLocalAuth(true);

      renderLogin();

      expect(
        await screen.findByRole("link", { name: /forgot password/i }),
      ).toHaveAttribute("href", "/forgot-password");
      expect(screen.getByRole("link", { name: /sign up/i })).toHaveAttribute(
        "href",
        "/sign-up",
      );
    });
  });

  describe("pending device code", () => {
    it("redirects to /accept-device when a pending code exists and no explicit redirect", async () => {
      setPendingDeviceCode("WXYZ2K7Q");

      renderLogin();
      await fillAndSubmit();

      expect(mockNavigate).toHaveBeenCalledWith("/accept-device?code=WXYZ2K7Q");
      expect(localStorage.getItem(PENDING_DEVICE_CODE_KEY)).toBeNull();
    });

    it("prefers an explicit redirect over the pending code", async () => {
      setPendingDeviceCode("WXYZ2K7Q");

      render(
        <MemoryRouter initialEntries={["/login?redirect=%2Fdevices"]}>
          <Login />
        </MemoryRouter>,
        { wrapper: createTestWrapper() },
      );
      await fillAndSubmit();

      expect(mockNavigate).toHaveBeenCalledWith("/devices");
      expect(hasPendingDeviceCode()).toBe(true);
    });

    it("does not consume the code when MFA is required", async () => {
      server.use(
        http.post("*/api/login", () =>
          HttpResponse.json(mockUserAuth({ token: "jwt" }), {
            status: 401,
            headers: { "x-mfa-token": "mfa-temp" },
          }),
        ),
      );
      setPendingDeviceCode("WXYZ2K7Q");

      renderLogin();
      await fillAndSubmit();

      expect(mockNavigate).toHaveBeenCalledWith("/mfa-login");
      expect(hasPendingDeviceCode()).toBe(true);
    });
  });

  describe("a provider sign-in on cloud with Tag Manager configured", () => {
    withTagManager();

    beforeEach(() => {
      localStorage.setItem("cookie-consent", "granted");
    });

    function redeemAs(signedUp: boolean) {
      server.use(
        http.get("*/api/auth/pending", () =>
          HttpResponse.json({
            name: "Alice Martins",
            email: "alice@acme.test",
            provider: "GitHub",
          }),
        ),
        http.post("*/api/auth/redeem", () =>
          HttpResponse.json({
            ...mockUserAuth({ token: VALID_JWT }),
            signed_up: signedUp,
          }),
        ),
        http.get("*/api/auth/user", () =>
          HttpResponse.json(mockUserAuth({ token: VALID_JWT })),
        ),
      );
    }

    it("counts the sign-up a provider sign-in made", async () => {
      redeemAs(true);
      renderLogin("/login?sso=complete&via=provider");

      await userEvent.click(
        await screen.findByRole("button", { name: "Continue" }),
      );

      await waitFor(() =>
        expect(signUpsPushed()).toEqual([
          expect.objectContaining({ event: "sign_up", method: "GitHub" }),
        ]),
      );
      await waitFor(() =>
        expect(mockNavigate).toHaveBeenCalledWith("/dashboard", {
          replace: true,
        }),
      );
    });

    it("counts nothing for a provider sign-in to an existing account", async () => {
      redeemAs(false);
      renderLogin("/login?sso=complete&via=provider");

      await userEvent.click(
        await screen.findByRole("button", { name: "Continue" }),
      );

      await waitFor(() =>
        expect(mockNavigate).toHaveBeenCalledWith("/dashboard", {
          replace: true,
        }),
      );
      expect(signUpsPushed()).toEqual([]);
    });
  });

  it("ends the session a sign-out handed to it", async () => {
    useAuthStore.setState({ token: VALID_JWT });
    render(
      <MemoryRouter
        initialEntries={[{ pathname: "/login", state: { signOut: true } }]}
      >
        <Login />
      </MemoryRouter>,
      { wrapper: createTestWrapper() },
    );

    await waitFor(() => expect(useAuthStore.getState().token).toBeNull());
  });
});

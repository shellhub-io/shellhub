import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router-dom";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { useAuthStore } from "@/stores/authStore";
import { setEdition } from "@/tests/edition";
import { mockUserAuth } from "@/tests/factories";
import { server } from "@/tests/msw";
import { mockSurveyPayload, surveyEnvironment } from "@/tests/onboardingSurvey";
import { VALID_JWT } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import { USERNAME_HINT } from "@/utils/validation";
import Setup from "../Setup";

const mockNavigate = vi.hoisted(() => vi.fn());

vi.mock("react-router-dom", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-router-dom")>();
  return { ...actual, useNavigate: () => mockNavigate };
});

import { getConfig, defaultConfig } from "@/env";

const mockGetConfig = vi.mocked(getConfig);

function renderSetup() {
  return render(
    <MemoryRouter>
      <Setup />
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
}

async function fillValidForm(user: ReturnType<typeof userEvent.setup>) {
  await user.type(screen.getByLabelText(/^name$/i), "Alice Smith");
  await user.type(screen.getByLabelText(/^username$/i), "alice");
  await user.type(screen.getByLabelText(/^email$/i), "alice@example.com");
  await user.type(screen.getByLabelText(/^password$/i), "Secret123");
  await user.type(screen.getByLabelText(/^confirm password$/i), "Secret123");
}
beforeEach(() => {
  vi.clearAllMocks();
  useAuthStore.setState(useAuthStore.getInitialState(), true);
  setEdition("community");
  server.use(
    http.post("*/api/setup", () => HttpResponse.json({ token: VALID_JWT })),
    http.get("*/api/auth/user", () =>
      HttpResponse.json(mockUserAuth({ user: "alice" })),
    ),
  );
});

describe("Setup", () => {
  describe("field validation — errors only after blur (onTouched mode)", () => {
    it("shows name error only after blurring an empty name field", async () => {
      const user = userEvent.setup();
      renderSetup();

      expect(screen.queryByText(/name is required/i)).not.toBeInTheDocument();

      await user.click(screen.getByLabelText(/^name$/i));
      await user.tab();

      expect(await screen.findByText(/name is required/i)).toBeInTheDocument();
    });

    it("shows username error only after blurring with a too-short value", async () => {
      const user = userEvent.setup();
      renderSetup();

      expect(screen.queryByText(USERNAME_HINT)).not.toBeInTheDocument();

      await user.type(screen.getByLabelText(/^username$/i), "ab");
      await user.tab();

      expect(await screen.findByText(USERNAME_HINT)).toBeInTheDocument();
    });

    it("shows email error only after blurring with an invalid address", async () => {
      const user = userEvent.setup();
      renderSetup();

      expect(
        screen.queryByText(/enter a valid email/i),
      ).not.toBeInTheDocument();

      await user.type(screen.getByLabelText(/^email$/i), "not-an-email");
      await user.tab();

      expect(
        await screen.findByText(/enter a valid email/i),
      ).toBeInTheDocument();
    });

    it("shows password error only after blurring an empty password field", async () => {
      const user = userEvent.setup();
      renderSetup();

      expect(screen.queryByText(/password must be/i)).not.toBeInTheDocument();

      await user.click(screen.getByLabelText(/^password$/i));
      await user.tab();

      expect(await screen.findByText(/password must be/i)).toBeInTheDocument();
    });

    it("shows 'Passwords do not match' after blurring confirm password with a mismatched value", async () => {
      const user = userEvent.setup();
      renderSetup();

      await user.type(screen.getByLabelText(/^password$/i), "Secret123");
      await user.type(
        screen.getByLabelText(/^confirm password$/i),
        "Different",
      );
      await user.tab();

      expect(
        await screen.findByText(/passwords do not match/i),
      ).toBeInTheDocument();
    });
  });

  describe("submit gate", () => {
    it("enables the submit button only when all fields are valid", async () => {
      const user = userEvent.setup();
      renderSetup();

      const submit = screen.getByRole("button", {
        name: /create and continue/i,
      });
      expect(submit).toBeDisabled();

      await fillValidForm(user);

      expect(submit).toBeEnabled();
    });
  });

  describe("successful submission", () => {
    it("signs in with the returned token and continues on the dashboard trail", async () => {
      const user = userEvent.setup();
      renderSetup();

      await fillValidForm(user);
      await user.click(
        screen.getByRole("button", { name: /create and continue/i }),
      );

      await waitFor(() =>
        expect(mockNavigate).toHaveBeenCalledWith("/dashboard", {
          replace: true,
          state: { firstRun: { fromSetup: true } },
        }),
      );
      expect(useAuthStore.getState()).toMatchObject({
        token: VALID_JWT,
        user: "alice",
      });
    });

    it("lays out what comes after setup as the rest of the trail", () => {
      renderSetup();

      expect(
        screen.getByRole("heading", { name: /get your first shell/i }),
      ).toBeInTheDocument();
      expect(
        screen.getByText(/create your account and namespace/i),
      ).toBeInTheDocument();
      expect(screen.getByText(/install the agent/i)).toBeInTheDocument();
      expect(screen.getByText(/open a shell on it/i)).toBeInTheDocument();
    });

    it("routes to login with a notice when auto-login fails after setup", async () => {
      server.use(
        http.get(
          "*/api/auth/user",
          () => new HttpResponse(null, { status: 500 }),
        ),
      );
      const user = userEvent.setup();
      renderSetup();

      await fillValidForm(user);
      await user.click(
        screen.getByRole("button", { name: /create and continue/i }),
      );

      await waitFor(() =>
        expect(mockNavigate).toHaveBeenCalledWith("/login", {
          replace: true,
          state: { notice: "Setup complete. Please sign in." },
        }),
      );
      expect(useAuthStore.getState().token).toBeNull();
      expect(screen.queryByText(/an error occurred/i)).not.toBeInTheDocument();
    });

    it("routes to login when setup issues no token", async () => {
      server.use(
        http.post("*/api/setup", () => HttpResponse.json({ token: "" })),
      );
      const user = userEvent.setup();
      renderSetup();

      await fillValidForm(user);
      await user.click(
        screen.getByRole("button", { name: /create and continue/i }),
      );

      await waitFor(() =>
        expect(mockNavigate).toHaveBeenCalledWith("/login", {
          replace: true,
          state: { notice: "Setup complete. Please sign in." },
        }),
      );
      expect(useAuthStore.getState().token).toBeNull();
    });
  });

  describe("error handling", () => {
    it("shows 'Setup has already been completed' on 409", async () => {
      server.use(
        http.post("*/api/setup", () => HttpResponse.json({}, { status: 409 })),
      );
      const user = userEvent.setup();
      renderSetup();

      await fillValidForm(user);
      await user.click(
        screen.getByRole("button", { name: /create and continue/i }),
      );

      expect(
        await screen.findByText(/setup has already been completed/i),
      ).toBeInTheDocument();
    });

    it("shows a generic error on unexpected server errors", async () => {
      server.use(
        http.post("*/api/setup", () => HttpResponse.json({}, { status: 500 })),
      );
      const user = userEvent.setup();
      renderSetup();

      await fillValidForm(user);
      await user.click(
        screen.getByRole("button", { name: /create and continue/i }),
      );

      expect(await screen.findByText(/an error occurred/i)).toBeInTheDocument();
    });
  });

  it("opens on the account step even when a survey is configured", async () => {
    const surveyApi = "https://forms.example.test/api/v1/client/ws1";
    mockGetConfig.mockReturnValue({
      ...defaultConfig,
      onboardingUrl: surveyApi,
    });
    server.use(
      http.get(`${surveyApi}/environment`, () =>
        HttpResponse.json(surveyEnvironment(mockSurveyPayload())),
      ),
    );
    renderSetup();

    expect(screen.getByLabelText(/^name$/i)).toBeInTheDocument();
  });
});

import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router-dom";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { mockUserAuth } from "@/tests/factories";
import { server } from "@/tests/msw";
import { tagManagerScripts, withTagManager } from "@/tests/tagManager";
import { createTestWrapper } from "@/tests/wrapper";
import {
  confirmationPasswordFor,
  forgetConfirmationPassword,
} from "@/utils/confirmationPassword";
import {
  clearPendingDeviceCode,
  setPendingDeviceCode,
} from "@/utils/navigation";
import { USERNAME_HINT } from "@/utils/validation";
import SignUp from "../SignUp";

const mockNavigate = vi.hoisted(() => vi.fn());

vi.mock("react-router-dom", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-router-dom")>();
  return { ...actual, useNavigate: () => mockNavigate };
});

function renderSignUp(search = "") {
  return render(
    <MemoryRouter initialEntries={[`/signup${search}`]}>
      <SignUp />
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
}

async function fillValidForm(
  user: ReturnType<typeof userEvent.setup>,
  overrides: {
    name?: string;
    username?: string;
    email?: string;
    password?: string;
    confirmPassword?: string;
    acceptMarketing?: boolean;
  } = {},
) {
  const {
    name = "Alice Smith",
    username = "alice",
    email = "alice@example.com",
    password = "Secret123",
    confirmPassword = "Secret123",
    acceptMarketing = false,
  } = overrides;

  await user.type(screen.getByLabelText(/^name$/i), name);
  await user.type(screen.getByLabelText(/^username$/i), username);
  await user.type(screen.getByLabelText(/^email$/i), email);
  await user.type(screen.getByLabelText(/^password$/i), password);
  await user.type(
    screen.getByLabelText(/^confirm password$/i),
    confirmPassword,
  );

  await user.click(screen.getByLabelText(/privacy policy/i));

  if (acceptMarketing) {
    await user.click(screen.getByLabelText(/news and updates/i));
  }
}

function captureRegisterBody() {
  const captured: { body?: Record<string, unknown> } = {};
  server.use(
    http.post("*/api/register", async ({ request }) => {
      captured.body = (await request.json()) as Record<string, unknown>;
      return new HttpResponse(null, { status: 204 });
    }),
  );
  return captured;
}

beforeEach(() => {
  forgetConfirmationPassword();
  vi.clearAllMocks();
  clearPendingDeviceCode();
  server.use(
    http.post("*/api/register", () => new HttpResponse(null, { status: 204 })),
    http.get("*/api/auth/connectors", () => HttpResponse.json([])),
  );
});

describe("SignUp", () => {
  it("offers signing up through each configured identity provider", async () => {
    server.use(
      http.get("*/api/auth/connectors", () =>
        HttpResponse.json([
          { id: "google", type: "google", name: "Google" },
          { id: "github", type: "github", name: "GitHub" },
        ]),
      ),
    );

    renderSignUp();

    expect(
      await screen.findByRole("button", { name: /Continue with Google/i }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /Continue with GitHub/i }),
    ).toBeInTheDocument();
  });

  it("tells the user the namespace and first device come after the account", () => {
    renderSignUp();

    expect(
      screen.getByText(
        /next you name a namespace and connect your first device/i,
      ),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(/namespace is created with it/i),
    ).not.toBeInTheDocument();
  });

  describe("successful submission", () => {
    it("navigates to confirm-account after valid submission, remembering the password for it", async () => {
      const user = userEvent.setup();
      renderSignUp();

      await fillValidForm(user, { acceptMarketing: true });
      await user.click(screen.getByRole("button", { name: /create account/i }));

      await waitFor(() =>
        expect(mockNavigate).toHaveBeenCalledWith(
          expect.stringContaining("/confirm-account"),
        ),
      );
      expect(confirmationPasswordFor("alice@example.com")).toBe("Secret123");
    });

    it("sends the pending device code with the registration", async () => {
      setPendingDeviceCode("wxyz-2k7q");
      const captured = captureRegisterBody();
      const user = userEvent.setup();
      renderSignUp();

      await fillValidForm(user);
      await user.click(screen.getByRole("button", { name: /create account/i }));

      await waitFor(() =>
        expect(captured.body).toMatchObject({ device_code: "WXYZ2K7Q" }),
      );
    });

    it("carries the pending device code to the confirm page", async () => {
      setPendingDeviceCode("wxyz-2k7q");
      const user = userEvent.setup();
      renderSignUp();

      await fillValidForm(user);
      await user.click(screen.getByRole("button", { name: /create account/i }));

      await waitFor(() =>
        expect(mockNavigate).toHaveBeenCalledWith(
          "/confirm-account?identifier=alice%40example.com&device=WXYZ2K7Q",
        ),
      );
    });

    it("sends no device code when none is pending", async () => {
      const captured = captureRegisterBody();
      const user = userEvent.setup();
      renderSignUp();

      await fillValidForm(user);
      await user.click(screen.getByRole("button", { name: /create account/i }));

      await waitFor(() =>
        expect(captured.body?.email).toBe("alice@example.com"),
      );
      expect(captured.body).not.toHaveProperty("device_code");
    });
  });

  describe("field validation on blur", () => {
    it("shows name error only after blurring an empty field", async () => {
      const user = userEvent.setup();
      renderSignUp();

      expect(screen.queryByText(/name is required/i)).not.toBeInTheDocument();

      const nameInput = screen.getByLabelText(/^name$/i);
      await user.click(nameInput);
      await user.tab();

      expect(await screen.findByText(/name is required/i)).toBeInTheDocument();
    });

    it("shows username error only after blurring a too-short field", async () => {
      const user = userEvent.setup();
      renderSignUp();

      expect(screen.queryByText(USERNAME_HINT)).not.toBeInTheDocument();

      await user.type(screen.getByLabelText(/^username$/i), "ab");
      await user.tab();

      expect(await screen.findByText(USERNAME_HINT)).toBeInTheDocument();
    });
  });

  describe("privacy policy gate", () => {
    it("keeps submit disabled when all text fields are valid but privacy policy is unchecked", async () => {
      const user = userEvent.setup();
      renderSignUp();

      expect(
        screen.getByRole("button", { name: /create account/i }),
      ).toBeDisabled();

      await user.type(screen.getByLabelText(/^name$/i), "Alice Smith");
      await user.type(screen.getByLabelText(/^username$/i), "alice");
      await user.type(screen.getByLabelText(/^email$/i), "alice@example.com");
      await user.type(screen.getByLabelText(/^password$/i), "Secret123");
      await user.type(
        screen.getByLabelText(/^confirm password$/i),
        "Secret123",
      );

      const submit = screen.getByRole("button", { name: /create account/i });
      expect(submit).toBeDisabled();
    });
  });

  describe("password mismatch", () => {
    it("shows 'Passwords do not match' only once confirmPassword is touched", async () => {
      const user = userEvent.setup();
      renderSignUp();

      await user.type(screen.getByLabelText(/^password$/i), "Secret123");

      expect(
        screen.queryByText(/passwords do not match/i),
      ).not.toBeInTheDocument();

      await user.type(
        screen.getByLabelText(/^confirm password$/i),
        "DifferentPass",
      );
      await user.tab();

      expect(
        await screen.findByText(/passwords do not match/i),
      ).toBeInTheDocument();
    });
  });

  describe("server field errors", () => {
    function setServerFieldError(fields: Record<string, string>) {
      server.use(
        http.post("*/api/register", () =>
          HttpResponse.json(
            { message: "user invalid", fields },
            { status: 400 },
          ),
        ),
      );
    }

    it("shows server-side username error on the username field and disables submit", async () => {
      setServerFieldError({ username: "invalid" });
      const user = userEvent.setup();
      renderSignUp();

      await fillValidForm(user);
      await user.click(screen.getByRole("button", { name: /create account/i }));

      expect(
        await screen.findByText(/this username already exists/i),
      ).toBeInTheDocument();

      expect(
        screen.getByRole("button", { name: /create account/i }),
      ).toBeDisabled();
    });

    it("shows server-side email error on the email field", async () => {
      setServerFieldError({ email: "invalid" });
      const user = userEvent.setup();
      renderSignUp();

      await fillValidForm(user);
      await user.click(screen.getByRole("button", { name: /create account/i }));

      expect(
        await screen.findByText(/this email is invalid or already in use/i),
      ).toBeInTheDocument();
    });

    it.each([
      ["disposable", /use a permanent email address/i],
      [
        "unreachable",
        /this domain cannot receive email\. check the spelling\./i,
      ],
    ])(
      "says why the server refused the email as %s, and keeps submit disabled until it changes",
      async (reason, message) => {
        setServerFieldError({ email: reason });
        const user = userEvent.setup();
        renderSignUp();

        await fillValidForm(user);
        await user.click(
          screen.getByRole("button", { name: /create account/i }),
        );

        expect(await screen.findByText(message)).toBeInTheDocument();
        expect(
          screen.getByRole("button", { name: /create account/i }),
        ).toBeDisabled();

        await user.type(screen.getByLabelText(/^email$/i), "m");

        await waitFor(() =>
          expect(screen.queryByText(message)).not.toBeInTheDocument(),
        );
        expect(
          screen.getByRole("button", { name: /create account/i }),
        ).toBeEnabled();
      },
    );

    it("clears the server field error after the user edits that field", async () => {
      setServerFieldError({ username: "invalid" });
      const user = userEvent.setup();
      renderSignUp();

      await fillValidForm(user);
      await user.click(screen.getByRole("button", { name: /create account/i }));

      await screen.findByText(/this username already exists/i);

      await user.type(screen.getByLabelText(/^username$/i), "a");

      await waitFor(() =>
        expect(
          screen.queryByText(/this username already exists/i),
        ).not.toBeInTheDocument(),
      );

      expect(
        screen.getByRole("button", { name: /create account/i }),
      ).toBeEnabled();
    });

    it("shows a field refused with a 409 on that field", async () => {
      server.use(
        http.post("*/api/register", () =>
          HttpResponse.json(
            { message: "user conflict", fields: { username: "invalid" } },
            { status: 409 },
          ),
        ),
      );
      const user = userEvent.setup();
      renderSignUp();

      await fillValidForm(user);
      await user.click(screen.getByRole("button", { name: /create account/i }));

      expect(
        await screen.findByText(/this username already exists/i),
      ).toBeInTheDocument();
    });
  });

  describe("while the request is in flight", () => {
    it("shows the button busy", async () => {
      server.use(http.post("*/api/register", () => new Promise(() => {})));
      const user = userEvent.setup();
      renderSignUp();

      await fillValidForm(user);
      await user.click(screen.getByRole("button", { name: /create account/i }));

      expect(
        await screen.findByRole("button", { name: /creating account/i }),
      ).toBeDisabled();
    });
  });

  describe("a session in the response", () => {
    it("shows the account created screen", async () => {
      server.use(
        http.post("*/api/register", () => HttpResponse.json(mockUserAuth())),
      );
      const user = userEvent.setup();
      renderSignUp();

      await fillValidForm(user);
      await user.click(screen.getByRole("button", { name: /create account/i }));

      expect(
        await screen.findByRole("heading", {
          name: /account creation successful/i,
        }),
      ).toBeInTheDocument();
      expect(mockNavigate).not.toHaveBeenCalled();
    });
  });

  describe("errors without a field", () => {
    it.each([
      [400, /some values are invalid/i],
      [500, /something went wrong on our side/i],
    ])("shows the message for a %i", async (status, message) => {
      server.use(
        http.post("*/api/register", () => HttpResponse.json({}, { status })),
      );
      const user = userEvent.setup();
      renderSignUp();

      await fillValidForm(user);
      await user.click(screen.getByRole("button", { name: /create account/i }));

      expect(await screen.findByText(message)).toBeInTheDocument();
      expect(mockNavigate).not.toHaveBeenCalled();
    });

    it("drops the message once a retry goes through", async () => {
      server.use(
        http.post("*/api/register", () =>
          HttpResponse.json({}, { status: 500 }),
        ),
      );
      const user = userEvent.setup();
      renderSignUp();
      await fillValidForm(user);
      await user.click(screen.getByRole("button", { name: /create account/i }));
      await screen.findByText(/something went wrong on our side/i);

      server.use(
        http.post(
          "*/api/register",
          () => new HttpResponse(null, { status: 204 }),
        ),
      );
      await user.click(screen.getByRole("button", { name: /create account/i }));

      await waitFor(() =>
        expect(
          screen.queryByText(/something went wrong on our side/i),
        ).not.toBeInTheDocument(),
      );
      expect(mockNavigate).toHaveBeenCalledWith(
        expect.stringContaining("/confirm-account"),
      );
    });
  });

  describe("on cloud with Tag Manager configured", () => {
    withTagManager();

    it("loads Tag Manager for a visitor who already accepted cookies", () => {
      localStorage.setItem("cookie-consent", "granted");

      renderSignUp();

      expect(tagManagerScripts()).toHaveLength(1);
      expect(
        screen.queryByRole("dialog", { name: "Cookie consent" }),
      ).toBeNull();
    });

    it("asks a visitor who has not chosen and loads Tag Manager once they accept", async () => {
      const user = userEvent.setup();
      renderSignUp();

      expect(tagManagerScripts()).toHaveLength(0);
      await user.click(screen.getByRole("button", { name: "Accept all" }));

      expect(tagManagerScripts()).toHaveLength(1);
      expect(
        screen.queryByRole("dialog", { name: "Cookie consent" }),
      ).toBeNull();
    });

    it("loads nothing once the visitor rejects", async () => {
      const user = userEvent.setup();
      renderSignUp();

      await user.click(screen.getByRole("button", { name: "Reject all" }));

      expect(tagManagerScripts()).toHaveLength(0);
      expect(localStorage.getItem("cookie-consent")).toBe("none");
    });
  });

  describe("on community", () => {
    afterEach(() => {
      localStorage.clear();
    });

    it("never asks for cookies nor loads Tag Manager", () => {
      localStorage.setItem("cookie-consent", "granted");
      renderSignUp();

      expect(
        screen.queryByRole("dialog", { name: "Cookie consent" }),
      ).toBeNull();
      expect(tagManagerScripts()).toHaveLength(0);
    });
  });
});

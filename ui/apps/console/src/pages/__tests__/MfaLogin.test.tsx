import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { useAuthStore } from "@/stores/authStore";
import { server } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import {
  PENDING_DEVICE_CODE_KEY,
  hasPendingDeviceCode,
  setPendingDeviceCode,
} from "@/utils/navigation";
import MfaLogin from "../MfaLogin";
import MfaRecover from "../MfaRecover";

function renderMfaLogin(initialEntry = "/login-mfa") {
  return render(
    <MemoryRouter initialEntries={[initialEntry]}>
      <Routes>
        <Route path="/login-mfa" element={<MfaLogin />} />
        <Route path="/login" element={<div>Login Page</div>} />
        <Route path="/dashboard" element={<div>Dashboard</div>} />
        <Route path="/devices" element={<div>Devices</div>} />
        <Route path="/accept-device" element={<div>Accept Device</div>} />
      </Routes>
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
}

async function fillCode(user: UserEvent, digits = 6, digitValue?: string) {
  const inputs = screen.getAllByRole("textbox");
  for (const [i, input] of inputs.slice(0, digits).entries()) {
    await user.type(input, digitValue ?? String(i + 1));
  }
}

async function submitCode(user: UserEvent) {
  await user.click(screen.getByRole("button", { name: /verify/i }));
}

function respondToCode(
  status: number,
  headers: () => Record<string, string> = () => ({}),
) {
  server.use(
    http.post("*/api/user/mfa/auth", () =>
      HttpResponse.json({}, { status, headers: headers() }),
    ),
  );
}

async function passSeconds(seconds: number) {
  for (let i = 0; i < seconds; i++) {
    await act(() => vi.advanceTimersByTimeAsync(1000));
  }
}

function lockOutMfa(secondsLeft: number) {
  respondToCode(429, () => ({
    "x-account-lockout": String(Math.floor(Date.now() / 1000) + secondsLeft),
  }));
}

describe("MfaLogin", () => {
  beforeEach(() => {
    localStorage.removeItem(PENDING_DEVICE_CODE_KEY);
    useAuthStore.setState(useAuthStore.getInitialState(), true);
    useAuthStore.setState({ mfaToken: "temp-mfa-token" });
  });

  it("redirects to login when no mfaToken", async () => {
    useAuthStore.setState({ mfaToken: null });
    renderMfaLogin();

    await waitFor(() => {
      expect(screen.getByText("Login Page")).toBeInTheDocument();
    });
  });

  it("keeps the user on the code step, with the token, after a wrong code", async () => {
    respondToCode(401);

    const user = userEvent.setup({ delay: null });
    renderMfaLogin();
    await fillCode(user, 6, "9");
    await submitCode(user);

    await screen.findByText("Invalid verification code");
    expect(useAuthStore.getState().mfaToken).toBe("temp-mfa-token");
    expect(screen.queryByText("Login Page")).not.toBeInTheDocument();
  });

  describe("lockout", () => {
    beforeEach(() => {
      vi.useFakeTimers({ shouldAdvanceTime: true });
    });

    afterEach(() => {
      vi.useRealTimers();
    });

    it("shows the lockout and its remaining time instead of a wrong-code message", async () => {
      lockOutMfa(30);

      const user = userEvent.setup({ delay: null });
      renderMfaLogin();
      await fillCode(user);
      await submitCode(user);

      await screen.findByText(/too many failed attempts/i);
      expect(
        screen.queryByText("Invalid verification code"),
      ).not.toBeInTheDocument();
      await passSeconds(1);
      expect(await screen.findByText(/\(2[89] seconds\)/)).toBeInTheDocument();
      expect(useAuthStore.getState().mfaToken).toBe("temp-mfa-token");
    });

    it("tells the user to try again once the lockout ends", async () => {
      lockOutMfa(1);

      const user = userEvent.setup({ delay: null });
      renderMfaLogin();
      await fillCode(user);
      await submitCode(user);

      await screen.findByText(/too many failed attempts/i);
      await passSeconds(3);
      expect(
        screen.getByText(/your timeout has finished/i),
      ).toBeInTheDocument();
    });

    it("shows the lockout without a countdown when the deadline header is missing", async () => {
      respondToCode(429);

      const user = userEvent.setup({ delay: null });
      renderMfaLogin();
      await fillCode(user);
      await submitCode(user);

      await screen.findByText(/too many failed attempts/i);
      await passSeconds(3);
      expect(
        screen.queryByText(/your timeout has finished/i),
      ).not.toBeInTheDocument();
      expect(screen.queryByText(/seconds|minutes/i)).not.toBeInTheDocument();
    });
  });

  it.each([
    [3, true],
    [6, false],
  ])("a %i-digit code leaves submit disabled: %s", async (digits, disabled) => {
    const user = userEvent.setup({ delay: null });
    renderMfaLogin();
    await fillCode(user, digits);

    const verify = screen.getByRole("button", { name: /verify/i });
    if (disabled) expect(verify).toBeDisabled();
    else expect(verify).not.toBeDisabled();
  });

  it("shows loading state during submission", async () => {
    server.use(http.post("*/api/user/mfa/auth", () => new Promise(() => {})));
    const user = userEvent.setup({ delay: null });
    renderMfaLogin();
    await fillCode(user);
    await submitCode(user);

    expect(await screen.findByText(/Verifying.../i)).toBeInTheDocument();
  });

  it("keeps the page the sign-in returns to on the way to a recovery code", () => {
    renderMfaLogin(
      `/login-mfa?redirect=${encodeURIComponent("/authorize/req-1")}`,
    );

    expect(
      screen.getByRole("link", { name: /use a recovery code/i }),
    ).toHaveAttribute(
      "href",
      `/mfa-recover?redirect=${encodeURIComponent("/authorize/req-1")}`,
    );
  });

  describe("errors from an earlier screen", () => {
    it("shows no error left from a failed recovery code", async () => {
      server.use(
        http.post("*/api/user/mfa/recover", () =>
          HttpResponse.json({}, { status: 403 }),
        ),
      );
      const user = userEvent.setup();
      const recover = render(
        <MemoryRouter>
          <MfaRecover />
        </MemoryRouter>,
        { wrapper: createTestWrapper() },
      );
      await user.type(
        screen.getByPlaceholderText(/recovery code/i),
        "BAD-CODE",
      );
      await user.click(screen.getByRole("button", { name: /recover/i }));
      await screen.findByText("Invalid recovery code");
      recover.unmount();

      renderMfaLogin();

      expect(
        screen.queryByText("Invalid recovery code"),
      ).not.toBeInTheDocument();
    });

    it("shows no error left from an earlier wrong code", async () => {
      respondToCode(401);
      const user = userEvent.setup({ delay: null });
      const first = renderMfaLogin();
      await fillCode(user, 6, "9");
      await submitCode(user);
      await screen.findByText("Invalid verification code");
      first.unmount();

      renderMfaLogin();

      expect(
        screen.queryByText("Invalid verification code"),
      ).not.toBeInTheDocument();
    });
  });

  describe("pending device code", () => {
    it("redirects to /accept-device when a pending code exists and no explicit redirect", async () => {
      const mockLoginWithMfa = vi.fn().mockResolvedValue(undefined);
      useAuthStore.setState({ loginWithMfa: mockLoginWithMfa });
      setPendingDeviceCode("WXYZ2K7Q");

      const user = userEvent.setup({ delay: null });
      renderMfaLogin();
      await fillCode(user);
      await submitCode(user);

      await waitFor(() => {
        expect(screen.getByText("Accept Device")).toBeInTheDocument();
      });
      expect(localStorage.getItem(PENDING_DEVICE_CODE_KEY)).toBeNull();
    });

    it("prefers an explicit redirect over the pending code", async () => {
      const mockLoginWithMfa = vi.fn().mockResolvedValue(undefined);
      useAuthStore.setState({ loginWithMfa: mockLoginWithMfa });
      setPendingDeviceCode("WXYZ2K7Q");

      const user = userEvent.setup({ delay: null });
      renderMfaLogin("/login-mfa?redirect=%2Fdevices");
      await fillCode(user);
      await submitCode(user);

      expect(await screen.findByText("Devices")).toBeInTheDocument();
      expect(mockLoginWithMfa).toHaveBeenCalledWith("123456");
      expect(hasPendingDeviceCode()).toBe(true);
    });
  });
});

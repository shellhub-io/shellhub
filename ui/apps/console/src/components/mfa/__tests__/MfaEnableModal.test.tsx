import {
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import type { ReactElement } from "react";
import { describe, it, expect, vi, beforeEach, onTestFinished } from "vitest";
import type { MfaGenerate } from "@/client";
import { mockUserAuth } from "@/tests/factories";
import { server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import MfaEnableModal from "../MfaEnableModal";

const render = (ui: ReactElement) =>
  rtlRender(ui, { wrapper: createTestWrapper() });

vi.mock("qrcode");

const mockMfaData: MfaGenerate = {
  link: "otpauth://totp/ShellHub:user@example.com?secret=ABCD1234&issuer=ShellHub",
  secret: "ABCD1234",
  recovery_codes: ["code1", "code2", "code3", "code4", "code5", "code6"],
};

describe("MfaEnableModal", () => {
  const onClose = vi.fn();
  const onSuccess = vi.fn();

  beforeEach(() => {
    vi.clearAllMocks();
    seedAuthStore();
    server.use(
      http.get("*/api/user/mfa/generate", () => HttpResponse.json(mockMfaData)),
      http.put(
        "*/api/user/mfa/enable",
        () => new HttpResponse(null, { status: 204 }),
      ),
      http.patch("*/api/users", () => new HttpResponse(null, { status: 204 })),
      http.get("*/api/auth/user", () =>
        HttpResponse.json(
          mockUserAuth({ recovery_email: "new-recovery@example.com" }),
        ),
      ),
    );
  });

  describe("Step 1: Recovery Email", () => {
    it("shows email input when no current recovery email", () => {
      render(
        <MfaEnableModal
          open={true}
          onClose={onClose}
          onSuccess={onSuccess}
          currentRecoveryEmail={null}
        />,
      );

      expect(screen.getByText(/Set Recovery Email/i)).toBeInTheDocument();
      expect(
        screen.getByPlaceholderText(/recovery@example\.com/i),
      ).toBeInTheDocument();
    });

    it("shows confirmation when recovery email already exists", () => {
      render(
        <MfaEnableModal
          open={true}
          onClose={onClose}
          onSuccess={onSuccess}
          currentRecoveryEmail="recovery@example.com"
        />,
      );

      expect(screen.getByText(/recovery@example.com/)).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: /continue/i }),
      ).toBeInTheDocument();
    });

    it("saves new recovery email and proceeds to step 2", async () => {
      const user = userEvent.setup();
      render(
        <MfaEnableModal
          open={true}
          onClose={onClose}
          onSuccess={onSuccess}
          currentRecoveryEmail={null}
        />,
      );

      const sent: unknown[] = [];
      server.use(
        http.patch("*/api/users", async ({ request }) => {
          sent.push(await request.json());
          return new HttpResponse(null, { status: 204 });
        }),
      );

      const emailInput = screen.getByPlaceholderText(/recovery@example\.com/i);
      await user.type(emailInput, "new-recovery@example.com");
      await user.type(screen.getByLabelText("Current Password"), "secret");

      const nextButton = screen.getByRole("button", { name: /save/i });
      await user.click(nextButton);

      await waitFor(() => {
        expect(screen.getByText(/Save Recovery Codes/i)).toBeInTheDocument();
      });
      expect(sent).toEqual([
        {
          recovery_email: "new-recovery@example.com",
          current_password: "secret",
        },
      ]);
    });

    it("waits on step 1 until the held recovery email is confirmed", async () => {
      const user = userEvent.setup();
      let confirmed = false;
      server.use(
        http.get("*/api/auth/user", () =>
          HttpResponse.json(
            mockUserAuth({
              recovery_email: confirmed
                ? "new-recovery@example.com"
                : "old@example.com",
            }),
          ),
        ),
      );
      render(
        <MfaEnableModal
          open={true}
          onClose={onClose}
          onSuccess={onSuccess}
          currentRecoveryEmail="old@example.com"
        />,
      );

      await user.click(
        screen.getByRole("button", { name: /use a different recovery email/i }),
      );
      await user.type(
        screen.getByPlaceholderText(/recovery@example\.com/i),
        "new-recovery@example.com",
      );
      await user.type(screen.getByLabelText("Current Password"), "secret");
      await user.click(screen.getByRole("button", { name: /save/i }));

      expect(
        await screen.findByText(
          /we sent a confirmation link to new-recovery@example\.com/i,
        ),
      ).toBeInTheDocument();

      await user.click(
        screen.getByRole("button", { name: /i opened the link/i }),
      );
      expect(
        await screen.findByText(
          /open the link we sent to new-recovery@example\.com first/i,
        ),
      ).toBeInTheDocument();
      expect(
        screen.queryByText(/Save Recovery Codes/i),
      ).not.toBeInTheDocument();

      confirmed = true;
      await user.click(
        screen.getByRole("button", { name: /i opened the link/i }),
      );
      expect(
        await screen.findByText(/Save Recovery Codes/i),
      ).toBeInTheDocument();
    });

    it("keeps Save disabled until the current password is entered", async () => {
      const user = userEvent.setup();
      render(
        <MfaEnableModal
          open={true}
          onClose={onClose}
          onSuccess={onSuccess}
          currentRecoveryEmail={null}
        />,
      );

      await user.type(
        screen.getByPlaceholderText(/recovery@example\.com/i),
        "new-recovery@example.com",
      );

      expect(screen.getByRole("button", { name: /save/i })).toBeDisabled();
    });

    it("says the current password is wrong on a 403", async () => {
      const user = userEvent.setup();
      server.use(
        http.patch("*/api/users", () => HttpResponse.json({}, { status: 403 })),
      );
      render(
        <MfaEnableModal
          open={true}
          onClose={onClose}
          onSuccess={onSuccess}
          currentRecoveryEmail={null}
        />,
      );

      await user.type(
        screen.getByPlaceholderText(/recovery@example\.com/i),
        "new-recovery@example.com",
      );
      await user.type(screen.getByLabelText("Current Password"), "wrong");
      await user.click(screen.getByRole("button", { name: /save/i }));

      expect(
        await screen.findByText("Current password is incorrect."),
      ).toBeInTheDocument();
    });

    it("asks an account created through a provider for no password", async () => {
      const user = userEvent.setup();
      seedAuthStore({ origin: "external" });
      const sent: unknown[] = [];
      server.use(
        http.patch("*/api/users", async ({ request }) => {
          sent.push(await request.json());
          return new HttpResponse(null, { status: 204 });
        }),
      );
      render(
        <MfaEnableModal
          open={true}
          onClose={onClose}
          onSuccess={onSuccess}
          currentRecoveryEmail={null}
        />,
      );

      expect(
        screen.queryByLabelText("Current Password"),
      ).not.toBeInTheDocument();
      await user.type(
        screen.getByPlaceholderText(/recovery@example\.com/i),
        "new-recovery@example.com",
      );
      await user.click(screen.getByRole("button", { name: /save/i }));

      await waitFor(() => {
        expect(screen.getByText(/Save Recovery Codes/i)).toBeInTheDocument();
      });
      expect(sent).toEqual([{ recovery_email: "new-recovery@example.com" }]);
    });

    it("tells a provider account to sign in again once its sign-in is too old", async () => {
      const user = userEvent.setup();
      seedAuthStore({ origin: "external" });
      server.use(
        http.patch("*/api/users", () => HttpResponse.json({}, { status: 403 })),
      );
      render(
        <MfaEnableModal
          open={true}
          onClose={onClose}
          onSuccess={onSuccess}
          currentRecoveryEmail={null}
        />,
      );

      await user.type(
        screen.getByPlaceholderText(/recovery@example\.com/i),
        "new-recovery@example.com",
      );
      await user.click(screen.getByRole("button", { name: /save/i }));

      expect(
        await screen.findByText(
          /sign in again through your identity provider/i,
        ),
      ).toBeInTheDocument();
    });

    it("shows error when email is already in use (409)", async () => {
      const user = userEvent.setup();
      server.use(
        http.patch("*/api/users", () => HttpResponse.json({}, { status: 409 })),
      );

      render(
        <MfaEnableModal
          open={true}
          onClose={onClose}
          onSuccess={onSuccess}
          currentRecoveryEmail={null}
        />,
      );

      const emailInput = screen.getByPlaceholderText(/recovery@example\.com/i);
      await user.type(emailInput, "duplicate@example.com");
      await user.type(screen.getByLabelText("Current Password"), "secret");

      const nextButton = screen.getByRole("button", { name: /save/i });
      await user.click(nextButton);

      await waitFor(() => {
        expect(screen.getByText(/email already in use/i)).toBeInTheDocument();
      });
    });

    it("confirms existing email and proceeds to step 2", async () => {
      const user = userEvent.setup();
      render(
        <MfaEnableModal
          open={true}
          onClose={onClose}
          onSuccess={onSuccess}
          currentRecoveryEmail="recovery@example.com"
        />,
      );

      const continueButton = screen.getByRole("button", { name: /continue/i });
      await user.click(continueButton);

      await waitFor(() => {
        expect(screen.getByText(/Save Recovery Codes/i)).toBeInTheDocument();
      });
    });
  });

  describe("Step 2: Recovery Codes", () => {
    const openRecoveryCodes = async () => {
      const user = userEvent.setup();
      render(
        <MfaEnableModal
          open={true}
          onClose={onClose}
          onSuccess={onSuccess}
          currentRecoveryEmail="recovery@example.com"
        />,
      );

      const continueButton = screen.getByRole("button", { name: /continue/i });
      await user.click(continueButton);
      await waitFor(() => {
        expect(screen.getByText(/Save Recovery Codes/i)).toBeInTheDocument();
      });
      return user;
    };

    it("displays all 6 recovery codes", async () => {
      await openRecoveryCodes();
      await waitFor(() => {
        mockMfaData.recovery_codes.forEach((code) => {
          expect(screen.getByText(code)).toBeInTheDocument();
        });
      });
    });

    it("copies the codes, one per line, and says so", async () => {
      const user = await openRecoveryCodes();
      vi.stubGlobal("isSecureContext", true);
      onTestFinished(() => {
        vi.unstubAllGlobals();
      });

      await user.click(screen.getByRole("button", { name: "Copy" }));

      expect(
        await screen.findByRole("button", { name: "Copied" }),
      ).toBeInTheDocument();
      expect(await navigator.clipboard.readText()).toBe(
        "code1\ncode2\ncode3\ncode4\ncode5\ncode6",
      );
    });

    it("requires saving confirmation before proceeding", async () => {
      const user = await openRecoveryCodes();

      const nextButton = screen.getByRole("button", { name: /next/i });
      expect(nextButton).toBeDisabled();

      const checkbox = screen.getByRole("checkbox");
      await user.click(checkbox);

      expect(nextButton).toBeEnabled();
    });
  });

  describe("Step 3: QR Code and Verification", () => {
    const openVerification = async () => {
      const user = userEvent.setup();
      render(
        <MfaEnableModal
          open={true}
          onClose={onClose}
          onSuccess={onSuccess}
          currentRecoveryEmail="recovery@example.com"
        />,
      );

      const continueButton = screen.getByRole("button", { name: /continue/i });
      await user.click(continueButton);
      await waitFor(() => {
        expect(screen.getByText(/Save Recovery Codes/i)).toBeInTheDocument();
      });

      const checkbox = screen.getByRole("checkbox");
      await user.click(checkbox);
      const nextButton = screen.getByRole("button", { name: /next/i });
      await user.click(nextButton);
      return user;
    };

    it("displays the QR code and the secret for manual entry", async () => {
      await openVerification();
      await waitFor(() => {
        expect(screen.getByText(/scan this qr code/i)).toBeInTheDocument();
      });
      expect(
        screen.getByRole("img", { name: "MFA QR code" }),
      ).toBeInTheDocument();
      expect(screen.getByDisplayValue(mockMfaData.secret)).toBeInTheDocument();
    });

    it("validates OTP and enables MFA on success, sending only the code", async () => {
      const user = await openVerification();
      let enableBody: unknown;
      server.use(
        http.put("*/api/user/mfa/enable", async ({ request }) => {
          enableBody = await request.json();
          return new HttpResponse(null, { status: 204 });
        }),
      );

      await waitFor(() => {
        expect(screen.getByText(/scan this qr code/i)).toBeInTheDocument();
      });

      const inputs = screen.getAllByRole("textbox");
      const otpInputs = inputs.filter(
        (input) => input.getAttribute("maxLength") === "1",
      );

      await user.type(otpInputs[0], "1");
      await user.type(otpInputs[1], "2");
      await user.type(otpInputs[2], "3");
      await user.type(otpInputs[3], "4");
      await user.type(otpInputs[4], "5");
      await user.type(otpInputs[5], "6");

      const verifyButton = screen.getByRole("button", { name: /verify/i });
      await user.click(verifyButton);

      await waitFor(() => {
        expect(
          screen.getByText(/MFA Enabled Successfully/i),
        ).toBeInTheDocument();
      });
      expect(enableBody).toEqual({ code: "123456" });
    });

    it("fills every cell when a code is pasted", async () => {
      const user = await openVerification();

      await waitFor(() => {
        expect(screen.getByText(/scan this qr code/i)).toBeInTheDocument();
      });

      const otpInputs = within(
        screen.getByRole("group", { name: "Verification Code" }),
      ).getAllByRole("textbox");
      await user.click(otpInputs[0]);
      await user.paste("123456");

      expect(
        otpInputs.map((input) => (input as HTMLInputElement).value),
      ).toEqual(["1", "2", "3", "4", "5", "6"]);
    });

    it("shows error on invalid OTP", async () => {
      const user = await openVerification();
      server.use(
        http.put("*/api/user/mfa/enable", () =>
          HttpResponse.json({}, { status: 403 }),
        ),
      );

      await waitFor(() => {
        expect(screen.getByText(/scan this qr code/i)).toBeInTheDocument();
      });

      const inputs = screen.getAllByRole("textbox");
      const otpInputs = inputs.filter(
        (input) => input.getAttribute("maxLength") === "1",
      );

      await user.type(otpInputs[0], "9");
      await user.type(otpInputs[1], "9");
      await user.type(otpInputs[2], "9");
      await user.type(otpInputs[3], "9");
      await user.type(otpInputs[4], "9");
      await user.type(otpInputs[5], "9");

      const verifyButton = screen.getByRole("button", { name: /verify/i });
      await user.click(verifyButton);

      await waitFor(() => {
        expect(
          screen.getByText(/invalid verification code/i),
        ).toBeInTheDocument();
      });
    });
  });

  describe("Step 4: Success", () => {
    it("shows success message and calls onSuccess", async () => {
      const user = userEvent.setup();
      render(
        <MfaEnableModal
          open={true}
          onClose={onClose}
          onSuccess={onSuccess}
          currentRecoveryEmail="recovery@example.com"
        />,
      );

      const continueButton = screen.getByRole("button", { name: /continue/i });
      await user.click(continueButton);
      await waitFor(() => {
        expect(screen.getByText(/Save Recovery Codes/i)).toBeInTheDocument();
      });

      const checkbox = screen.getByRole("checkbox");
      await user.click(checkbox);
      const nextButton = screen.getByRole("button", { name: /next/i });
      await user.click(nextButton);

      await waitFor(() => {
        expect(screen.getByText(/scan this qr code/i)).toBeInTheDocument();
      });

      const inputs = screen.getAllByRole("textbox");
      const otpInputs = inputs.filter(
        (input) => input.getAttribute("maxLength") === "1",
      );

      await user.type(otpInputs[0], "1");
      await user.type(otpInputs[1], "2");
      await user.type(otpInputs[2], "3");
      await user.type(otpInputs[3], "4");
      await user.type(otpInputs[4], "5");
      await user.type(otpInputs[5], "6");

      const verifyButton = screen.getByRole("button", { name: /verify/i });
      await user.click(verifyButton);

      await waitFor(() => {
        expect(
          screen.getByText(/MFA Enabled Successfully/i),
        ).toBeInTheDocument();
      });

      const doneButton = screen.getByText(/done/i);
      await user.click(doneButton);

      expect(onSuccess).toHaveBeenCalled();
      expect(onClose).toHaveBeenCalled();
    });
  });

  it("is back on step 1 as soon as it is cancelled and reopened", async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <MfaEnableModal
        open={true}
        onClose={onClose}
        onSuccess={onSuccess}
        currentRecoveryEmail="recovery@example.com"
      />,
    );

    await user.click(screen.getByRole("button", { name: /continue/i }));
    await waitFor(() => {
      expect(screen.getByText(/Save Recovery Codes/i)).toBeInTheDocument();
    });

    await user.click(screen.getByRole("button", { name: /cancel/i }));
    expect(onClose).toHaveBeenCalled();

    rerender(
      <MfaEnableModal
        open={false}
        onClose={onClose}
        onSuccess={onSuccess}
        currentRecoveryEmail="recovery@example.com"
      />,
    );
    rerender(
      <MfaEnableModal
        open={true}
        onClose={onClose}
        onSuccess={onSuccess}
        currentRecoveryEmail="recovery@example.com"
      />,
    );

    expect(screen.getByText(/Confirm Recovery Email/i)).toBeInTheDocument();
    expect(screen.queryByText(/Save Recovery Codes/i)).not.toBeInTheDocument();
  });

  describe("Error Handling", () => {
    it("handles API errors when generating MFA codes", async () => {
      const user = userEvent.setup();
      server.use(
        http.get("*/api/user/mfa/generate", () =>
          HttpResponse.json({}, { status: 500 }),
        ),
      );

      render(
        <MfaEnableModal
          open={true}
          onClose={onClose}
          onSuccess={onSuccess}
          currentRecoveryEmail="recovery@example.com"
        />,
      );

      const continueButton = screen.getByRole("button", { name: /continue/i });
      await user.click(continueButton);

      await waitFor(() => {
        expect(screen.getByText(/failed to generate/i)).toBeInTheDocument();
      });
    });
  });
});

import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { useAuthStore } from "@/stores/authStore";
import { mockUserAuth } from "@/tests/factories";
import { server } from "@/tests/msw";
import {
  signUpsPushed,
  tagManagerScripts,
  withTagManager,
} from "@/tests/tagManager";
import { createTestWrapper } from "@/tests/wrapper";
import {
  confirmationPasswordFor,
  forgetConfirmationPassword,
  rememberConfirmationPassword,
} from "@/utils/confirmationPassword";
import {
  clearPendingDeviceCode,
  getPendingDeviceCode,
  setPendingDeviceCode,
} from "@/utils/navigation";
import ConfirmAccount from "../ConfirmAccount";

function RouteState() {
  const { search, state } = useLocation();
  return (
    <>
      <output aria-label="Route state">{JSON.stringify(state)}</output>
      <output aria-label="Route search">{search}</output>
    </>
  );
}

const typedAtSignUp = "typed-at-sign-up";

function renderConfirmAccount(
  search = "",
  state?: unknown,
  { passwordRemembered = true } = {},
) {
  const identifier = new URLSearchParams(search).get("identifier");
  if (identifier && passwordRemembered) {
    rememberConfirmationPassword(identifier, typedAtSignUp);
  }
  const user = userEvent.setup(
    vi.isFakeTimers() ? { advanceTimers: vi.advanceTimersByTime } : {},
  );
  render(
    <MemoryRouter
      initialEntries={[{ pathname: "/confirm-account", search, state }]}
    >
      <Routes>
        <Route
          path="/confirm-account"
          element={
            <>
              <ConfirmAccount />
              <RouteState />
            </>
          }
        />
        <Route path="/login" element={<div>Login Page</div>} />
        <Route path="/dashboard" element={<div>Dashboard</div>} />
        <Route
          path="/accept-device"
          element={
            <>
              <div>Accept Device</div>
              <RouteState />
            </>
          }
        />
      </Routes>
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
  return user;
}

async function submitCode(
  user: ReturnType<typeof userEvent.setup>,
  code: string,
) {
  await user.click(screen.getAllByRole("textbox")[0]);
  await user.paste(code);
  await user.click(screen.getByRole("button", { name: "Confirm" }));
}

const typedOnThePage = "typed-on-the-page";

async function confirmFromEmailLink(search: string) {
  const user = renderConfirmAccount(search, undefined, {
    passwordRemembered: false,
  });
  await user.type(screen.getByLabelText("Password"), typedOnThePage);
  await user.click(screen.getByRole("button", { name: "Confirm" }));
  return user;
}

function respondToCode(status: number, headers: Record<string, string> = {}) {
  server.use(
    http.post("*/api/user/confirm_account", () =>
      HttpResponse.json({}, { status, headers }),
    ),
  );
}

function confirmWith(sent: unknown[]) {
  server.use(
    http.post("*/api/user/confirm_account", async ({ request }) => {
      sent.push(await request.json());
      return HttpResponse.json(mockUserAuth({ token: "session-token" }));
    }),
  );
}

function resendWith(sent: unknown[]) {
  server.use(
    http.post("*/api/user/resend_email", async ({ request }) => {
      sent.push(await request.json());
      return new HttpResponse(null, { status: 200 });
    }),
  );
}

beforeEach(() => {
  clearPendingDeviceCode();
  forgetConfirmationPassword();
  useAuthStore.setState(useAuthStore.getInitialState(), true);
  server.use(
    http.post(
      "*/api/user/resend_email",
      () => new HttpResponse(null, { status: 200 }),
    ),
  );
});

describe("ConfirmAccount", () => {
  it("sends to the login without an identifier", async () => {
    renderConfirmAccount();

    expect(await screen.findByText("Login Page")).toBeInTheDocument();
  });

  it("names the address the code went to", () => {
    renderConfirmAccount("?identifier=john%40example.com");

    expect(screen.getByText(/john@example\.com/)).toBeInTheDocument();
  });

  it("signs in and opens the console on the right code", async () => {
    const sent: unknown[] = [];
    confirmWith(sent);

    const user = renderConfirmAccount("?identifier=john_doe");
    await submitCode(user, "042917");

    expect(await screen.findByText("Dashboard")).toBeInTheDocument();
    expect(sent).toEqual([
      { identifier: "john_doe", code: "042917", password: typedAtSignUp },
    ]);
    expect(useAuthStore.getState().token).toBe("session-token");
  });

  describe("in a tab that does not remember the password", () => {
    it("asks for the password and sends it with the typed code", async () => {
      const sent: unknown[] = [];
      confirmWith(sent);

      const user = renderConfirmAccount("?identifier=john_doe", undefined, {
        passwordRemembered: false,
      });
      await user.type(screen.getByLabelText("Password"), "typed-here");
      await submitCode(user, "042917");

      expect(await screen.findByText("Dashboard")).toBeInTheDocument();
      expect(sent).toEqual([
        { identifier: "john_doe", code: "042917", password: "typed-here" },
      ]);
    });

    it("sends nothing for a complete code with no password, by the button or by Enter", async () => {
      const sent: unknown[] = [];
      confirmWith(sent);

      const user = renderConfirmAccount("?identifier=john_doe", undefined, {
        passwordRemembered: false,
      });
      await user.click(screen.getAllByRole("textbox")[0]);
      await user.paste("042917");

      expect(screen.getByRole("button", { name: "Confirm" })).toBeDisabled();

      await user.click(screen.getByLabelText("Password"));
      await user.keyboard("{Enter}");

      expect(sent).toEqual([]);
      expect(screen.queryByText("Dashboard")).not.toBeInTheDocument();
    });

    it("holds the code a link carries until the password is typed", async () => {
      const sent: unknown[] = [];
      confirmWith(sent);

      const user = renderConfirmAccount(
        "?identifier=john%40example.com&code=042917",
        undefined,
        { passwordRemembered: false },
      );

      expect(screen.getByLabelText("Route search")).toHaveTextContent(
        "?identifier=john%40example.com",
      );
      expect(sent).toEqual([]);
      expect(
        screen.queryByRole("group", { name: "Confirmation code" }),
      ).not.toBeInTheDocument();

      await user.type(screen.getByLabelText("Password"), "typed-here");
      await user.click(screen.getByRole("button", { name: "Confirm" }));

      expect(await screen.findByText("Dashboard")).toBeInTheDocument();
      expect(sent).toEqual([
        {
          identifier: "john@example.com",
          code: "042917",
          password: "typed-here",
        },
      ]);
    });

    it("gives way to the cells and keeps the pending device when the link's code or the typed password is refused", async () => {
      respondToCode(401);
      setPendingDeviceCode("WXYZ2K7Q");

      const user = renderConfirmAccount(
        "?identifier=john%40example.com&code=042917&device=WXYZ2K7Q",
        undefined,
        { passwordRemembered: false },
      );
      await user.type(screen.getByLabelText("Password"), "a-typo");
      await user.click(screen.getByRole("button", { name: "Confirm" }));

      expect(
        await screen.findByText(/or the password is not the one/i),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("group", { name: "Confirmation code" }),
      ).toBeInTheDocument();
      expect(getPendingDeviceCode()).toBe("WXYZ2K7Q");
    });
  });

  it("forgets the remembered password once the account is confirmed", async () => {
    confirmWith([]);

    const user = renderConfirmAccount("?identifier=john_doe");
    await submitCode(user, "042917");

    expect(await screen.findByText("Dashboard")).toBeInTheDocument();
    expect(confirmationPasswordFor("john_doe")).toBe("");
  });

  it("lands on the accept-device page for the device a link carries", async () => {
    confirmWith([]);

    await confirmFromEmailLink(
      "?identifier=john%40example.com&code=042917&device=WXYZ2K7Q",
    );

    expect(await screen.findByText("Accept Device")).toBeInTheDocument();
    expect(screen.getByLabelText("Route search")).toHaveTextContent(
      "?code=WXYZ2K7Q",
    );
  });

  it("sends an account that must sign in with its password to the login", async () => {
    server.use(
      http.post(
        "*/api/user/confirm_account",
        () => new HttpResponse(null, { status: 204 }),
      ),
    );

    const user = renderConfirmAccount("?identifier=john_doe");
    await submitCode(user, "042917");

    expect(await screen.findByText("Login Page")).toBeInTheDocument();
    expect(useAuthStore.getState().token).toBeNull();
  });

  it("keeps the linked device pending for the sign-in when confirming does not sign in", async () => {
    server.use(
      http.post(
        "*/api/user/confirm_account",
        () => new HttpResponse(null, { status: 204 }),
      ),
    );

    await confirmFromEmailLink(
      "?identifier=john%40example.com&code=042917&device=WXYZ2K7Q",
    );

    expect(await screen.findByText("Login Page")).toBeInTheDocument();
    expect(getPendingDeviceCode()).toBe("WXYZ2K7Q");
  });

  it("keeps the code and says so when the server fails", async () => {
    respondToCode(500);

    const user = renderConfirmAccount("?identifier=john_doe");
    await submitCode(user, "042917");

    expect(
      await screen.findByText(/something went wrong/i),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(/code is wrong, expired or already used/i),
    ).not.toBeInTheDocument();
    expect(screen.getAllByRole("textbox")[0]).toHaveValue("0");
  });

  it("drops a linked code that failed from the URL, so a reload does not guess it again", async () => {
    respondToCode(401);

    await confirmFromEmailLink("?identifier=john%40example.com&code=042917");

    expect(
      await screen.findByText(/code is wrong, expired or already used/i),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("status", { name: "Route search" }),
    ).toHaveTextContent("?identifier=john%40example.com");
    expect(
      screen.getByRole("status", { name: "Route search" }).textContent,
    ).not.toContain("code=");
  });

  it("keeps the link's device for a retry after the server failed", async () => {
    let attempts = 0;
    server.use(
      http.post("*/api/user/confirm_account", () => {
        attempts += 1;
        return attempts === 1
          ? HttpResponse.json({}, { status: 500 })
          : HttpResponse.json(mockUserAuth({ token: "session-token" }));
      }),
    );

    const user = await confirmFromEmailLink(
      "?identifier=john%40example.com&code=042917&device=WXYZ2K7Q",
    );
    await screen.findByText(/something went wrong/i);
    await user.click(screen.getByRole("button", { name: "Confirm" }));

    expect(await screen.findByText("Accept Device")).toBeInTheDocument();
    expect(screen.getByLabelText("Route search")).toHaveTextContent(
      "?code=WXYZ2K7Q",
    );
  });

  it("keeps the pending device when a typed code is refused, since it may be a typo", async () => {
    setPendingDeviceCode("WXYZ2K7Q");
    respondToCode(401);

    const user = renderConfirmAccount(
      "?identifier=john%40example.com&device=WXYZ2K7Q",
    );
    await submitCode(user, "042917");

    expect(
      await screen.findByText(/code is wrong, expired or already used/i),
    ).toBeInTheDocument();
    expect(getPendingDeviceCode()).toBe("WXYZ2K7Q");
  });

  it("clears the cells and says so on a wrong code", async () => {
    respondToCode(401);

    const user = renderConfirmAccount("?identifier=john_doe");
    await submitCode(user, "042917");

    expect(
      await screen.findByText(/code is wrong, expired or already used/i),
    ).toBeInTheDocument();
    for (const input of screen.getAllByRole("textbox")) {
      expect(input).toHaveValue("");
    }
  });

  describe("lockout", () => {
    beforeEach(() => {
      vi.useFakeTimers({ shouldAdvanceTime: true });
    });

    afterEach(() => {
      vi.useRealTimers();
    });

    it("shows the remaining time and refuses another code until it ends", async () => {
      const epoch = Math.floor(Date.now() / 1000) + 30;
      respondToCode(429, { "x-account-lockout": String(epoch) });

      const user = renderConfirmAccount("?identifier=john_doe");
      await submitCode(user, "042917");

      expect(
        await screen.findByText(/too many failed attempts/i),
      ).toBeInTheDocument();
      await act(() => vi.advanceTimersByTimeAsync(1000));
      expect(screen.getByText(/\(2\d seconds\)/)).toBeInTheDocument();

      await user.click(screen.getAllByRole("textbox")[0]);
      await user.paste("042917");
      expect(screen.getByRole("button", { name: "Confirm" })).toBeDisabled();

      await act(() => vi.advanceTimersByTimeAsync(30_000));
      expect(screen.getByText(/you can try again/i)).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "Confirm" })).toBeEnabled();
    });
  });

  describe("notices that go stale", () => {
    it("drops the wrong-code message once a resend goes out", async () => {
      respondToCode(401);

      const user = renderConfirmAccount("?identifier=john_doe");
      await submitCode(user, "042917");
      expect(
        await screen.findByText(/code is wrong, expired or already used/i),
      ).toBeInTheDocument();

      await user.click(screen.getByRole("button", { name: /resend email/i }));

      expect(
        await screen.findByText(/we sent the code again/i),
      ).toBeInTheDocument();
      expect(
        screen.queryByText(/code is wrong, expired or already used/i),
      ).not.toBeInTheDocument();
    });

    it("keeps the lockout message when a resend goes out during it", async () => {
      const epoch = Math.floor(Date.now() / 1000) + 30;
      respondToCode(429, { "x-account-lockout": String(epoch) });

      const user = renderConfirmAccount("?identifier=john_doe");
      await submitCode(user, "042917");
      await screen.findByText(/too many failed attempts/i);
      await user.click(screen.getByRole("button", { name: /resend email/i }));

      expect(
        await screen.findByText(/we sent the code again/i),
      ).toBeInTheDocument();
      expect(screen.getByText(/too many failed attempts/i)).toBeInTheDocument();
    });

    it("keeps a lockout that a code tripped while a resend was on its way", async () => {
      const epoch = Math.floor(Date.now() / 1000) + 30;
      respondToCode(429, { "x-account-lockout": String(epoch) });
      let answerResend!: () => void;
      server.use(
        http.post(
          "*/api/user/resend_email",
          () =>
            new Promise<Response>((resolve) => {
              answerResend = () =>
                resolve(new HttpResponse(null, { status: 200 }));
            }),
        ),
      );

      const user = renderConfirmAccount("?identifier=john_doe");
      await user.click(screen.getByRole("button", { name: /resend email/i }));
      await submitCode(user, "042917");
      await screen.findByText(/too many failed attempts/i);
      answerResend();

      expect(
        await screen.findByText(/we sent the code again/i),
      ).toBeInTheDocument();
      expect(screen.getByText(/too many failed attempts/i)).toBeInTheDocument();
    });

    it("keeps the wrong-code message when the resend fails", async () => {
      respondToCode(401);
      server.use(
        http.post("*/api/user/resend_email", () =>
          HttpResponse.json({}, { status: 500 }),
        ),
      );

      const user = renderConfirmAccount("?identifier=john_doe");
      await submitCode(user, "042917");
      await screen.findByText(/code is wrong, expired or already used/i);
      await user.click(screen.getByRole("button", { name: /resend email/i }));

      expect(
        await screen.findByText(/failed to resend email/i),
      ).toBeInTheDocument();
      expect(
        screen.getByText(/code is wrong, expired or already used/i),
      ).toBeInTheDocument();
    });

    it("drops the resend notice once a code is submitted", async () => {
      respondToCode(401);

      const user = renderConfirmAccount("?identifier=john_doe");
      await user.click(screen.getByRole("button", { name: /resend email/i }));
      await screen.findByText(/we sent the code again/i);

      await submitCode(user, "042917");

      expect(
        await screen.findByText(/code is wrong, expired or already used/i),
      ).toBeInTheDocument();
      expect(
        screen.queryByText(/we sent the code again/i),
      ).not.toBeInTheDocument();
    });
  });

  describe("resend", () => {
    it("asks for the email by the identifier and counts the cooldown down", async () => {
      const sent: unknown[] = [];
      resendWith(sent);

      const user = renderConfirmAccount("?identifier=john_doe");
      await user.click(screen.getByRole("button", { name: /resend email/i }));

      expect(
        await screen.findByText(/we sent the code again/i),
      ).toBeInTheDocument();
      expect(sent).toEqual([{ identifier: "john_doe" }]);
      expect(
        screen.getByRole("button", { name: /resend email \(\d+s\)/i }),
      ).toBeDisabled();
    });

    it("sends a fresh code once on arrival from the sign-in, and consumes the request so a reload does not resend", async () => {
      const sent: unknown[] = [];
      resendWith(sent);

      renderConfirmAccount("?identifier=john_doe", { sendCode: true });

      expect(
        await screen.findByRole("button", { name: /resend email \(\d+s\)/i }),
      ).toBeDisabled();
      expect(sent).toEqual([{ identifier: "john_doe" }]);
      expect(
        screen.getByRole("status", { name: "Route state" }),
      ).toHaveTextContent("null");
    });

    it("shows no error when the arrival send is throttled, and waits out the cooldown", async () => {
      server.use(
        http.post("*/api/user/resend_email", () =>
          HttpResponse.json({}, { status: 429 }),
        ),
      );

      renderConfirmAccount("?identifier=john_doe", { sendCode: true });

      expect(
        await screen.findByRole("button", { name: /resend email \(\d+s\)/i }),
      ).toBeDisabled();
      expect(screen.queryByText(/wait a minute/i)).not.toBeInTheDocument();
    });

    it("sends nothing on arrival from the sign-up, which already sent the code", async () => {
      const sent: unknown[] = [];
      resendWith(sent);

      renderConfirmAccount("?identifier=john%40example.com");

      expect(
        await screen.findByRole("button", { name: "Resend Email" }),
      ).toBeEnabled();
      expect(sent).toEqual([]);
    });

    it.each([
      { status: 429, message: /wait a minute/i },
      { status: 500, message: /failed to resend email/i },
    ])(
      "shows $message when the resend answers $status",
      async ({ status, message }) => {
        server.use(
          http.post("*/api/user/resend_email", () =>
            HttpResponse.json({}, { status }),
          ),
        );

        const user = renderConfirmAccount("?identifier=john_doe");
        await user.click(screen.getByRole("button", { name: /resend email/i }));

        expect(await screen.findByText(message)).toBeInTheDocument();
      },
    );
  });

  describe("on cloud with Tag Manager configured", () => {
    withTagManager();

    it("counts the sign-up and opens the console", async () => {
      localStorage.setItem("cookie-consent", "granted");
      confirmWith([]);

      const user = renderConfirmAccount("?identifier=john_doe");
      await submitCode(user, "042917");

      expect(await screen.findByText("Dashboard")).toBeInTheDocument();
      expect(signUpsPushed()).toEqual([
        expect.objectContaining({ event: "sign_up", method: "email" }),
      ]);
      expect(tagManagerScripts()).toHaveLength(1);
    });

    it("counts nothing when the visitor rejected cookies", async () => {
      localStorage.setItem("cookie-consent", "denied");
      confirmWith([]);

      const user = renderConfirmAccount("?identifier=john_doe");
      await submitCode(user, "042917");

      expect(await screen.findByText("Dashboard")).toBeInTheDocument();
      expect(signUpsPushed()).toEqual([]);
      expect(tagManagerScripts()).toHaveLength(0);
    });

    it("asks for cookies when the visitor has not chosen", () => {
      renderConfirmAccount("?identifier=john_doe");

      expect(
        screen.getByRole("dialog", { name: "Cookie consent" }),
      ).toBeInTheDocument();
    });
  });
});

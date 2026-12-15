import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { Route, Routes } from "react-router-dom";
import { server } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { useAuthStore } from "@/stores/authStore";
import CliLogin from "../CliLogin";

const challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM";
const state = "a-state-of-sixteen-chars";

function renderPage(query: string) {
  return render(
    <Routes>
      <Route path="/cli/login" element={<CliLogin />} />
      <Route path="/login" element={<div>sign in</div>} />
    </Routes>,
    { wrapper: createTestWrapper({ initialEntries: [`/cli/login?${query}`] }) },
  );
}

describe("CliLogin", () => {
  afterEach(() => {
    useAuthStore.setState({ token: null });
  });

  it("sends a signed-out visitor to sign in", () => {
    useAuthStore.setState({ token: null });
    renderPage(`port=50123&state=${state}&challenge=${challenge}`);

    expect(screen.getByText("sign in")).toBeInTheDocument();
  });

  it("refuses a link without a valid challenge", () => {
    seedAuthStore();
    renderPage(`port=50123&state=${state}&challenge=short`);

    expect(
      screen.getByRole("heading", { name: /link is incomplete/i }),
    ).toBeInTheDocument();
  });

  it("hands the code to the loopback callback and never another host", async () => {
    const originalLocation = window.location;
    const assign = vi.fn();
    Object.defineProperty(window, "location", {
      writable: true,
      value: { ...originalLocation, assign },
    });

    try {
      const user = userEvent.setup();
      seedAuthStore();

      let sent: unknown;
      server.use(
        http.post("*/api/cli/login/codes", async ({ request }) => {
          sent = await request.json();
          return HttpResponse.json({ code: "the-code" });
        }),
      );

      renderPage(
        `port=50123&state=${state}&challenge=${challenge}&host=evil.example`,
      );

      await user.click(screen.getByRole("button", { name: /sign in/i }));

      expect(
        await screen.findByRole("heading", { name: /signed in/i }),
      ).toBeInTheDocument();
      expect(sent).toEqual({ challenge });

      const target = new URL(assign.mock.calls[0][0] as string);
      expect(target.host).toBe("127.0.0.1:50123");
      expect(target.pathname).toBe("/callback");
      expect(target.searchParams.get("code")).toBe("the-code");
      expect(target.searchParams.get("state")).toBe(state);
    } finally {
      Object.defineProperty(window, "location", {
        writable: true,
        value: originalLocation,
      });
    }
  });
});

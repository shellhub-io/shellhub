import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { describe, it, expect, beforeEach } from "vitest";
import { useAuthStore } from "@/stores/authStore";
import { mockUserAuth } from "@/tests/factories";
import { signUpsPushed, withTagManager } from "@/tests/tagManager";
import AccountCreated from "../AccountCreated";

beforeEach(() => {
  useAuthStore.setState({ token: null, userId: null, onboardingSurvey: null });
});

describe("AccountCreated", () => {
  it("signs an invited user in with the session the sign-up returned, onboarding survey included", () => {
    const signUpAuth = mockUserAuth({
      token: "signup-token",
      tenant: "tenant-abc",
      id: "user-new",
      onboarding_survey: "pending",
    });

    render(
      <MemoryRouter initialEntries={["/sign-up?sig=x"]}>
        <AccountCreated auth={signUpAuth} />
      </MemoryRouter>,
    );

    const auth = useAuthStore.getState();
    expect(auth.token).toBe("signup-token");
    expect(auth.tenant).toBe("tenant-abc");
    expect(auth.userId).toBe("user-new");
    expect(auth.onboardingSurvey).toBe("pending");
  });

  describe("on cloud with Tag Manager configured", () => {
    const invited = mockUserAuth({
      token: "signup-token",
      tenant: "tenant-abc",
    });

    withTagManager();

    function renderInvited() {
      render(
        <MemoryRouter initialEntries={["/sign-up?sig=x"]}>
          <Routes>
            <Route
              path="/sign-up"
              element={<AccountCreated auth={invited} />}
            />
            <Route path="/accept-invite" element={<div>Accept invite</div>} />
          </Routes>
        </MemoryRouter>,
      );
    }

    it("counts the sign-up once and moves on to the invitation", async () => {
      localStorage.setItem("cookie-consent", "granted");
      renderInvited();

      expect(signUpsPushed()).toEqual([
        expect.objectContaining({ event: "sign_up", method: "email" }),
      ]);
      await userEvent
        .setup()
        .click(screen.getByRole("button", { name: "Redirect" }));

      expect(screen.getByText("Accept invite")).toBeInTheDocument();
    });

    it("counts nothing without consent", () => {
      renderInvited();

      expect(signUpsPushed()).toEqual([]);
    });
  });
});

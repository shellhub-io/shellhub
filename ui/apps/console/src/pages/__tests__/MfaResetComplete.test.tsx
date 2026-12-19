import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import {
  MemoryRouter,
  Route,
  Routes,
  useLocation,
  useNavigate,
} from "react-router-dom";
import { describe, it, expect } from "vitest";
import { useAuthStore } from "@/stores/authStore";
import { server } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import MfaResetComplete from "../MfaResetComplete";

function LoginNotice() {
  const { state } = useLocation() as {
    state: { notice?: string; signOut?: boolean } | null;
  };
  return (
    <div>
      Login{state?.signOut ? " after sign-out" : ""}: {state?.notice}
    </div>
  );
}

function HistoryButtons() {
  const navigate = useNavigate();
  return (
    <>
      <button type="button" onClick={() => void navigate(-1)}>
        Back
      </button>
      <button type="button" onClick={() => void navigate(1)}>
        Forward
      </button>
    </>
  );
}

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/reset-mfa?id=user-1"]}>
      <Routes>
        <Route path="/reset-mfa" element={<MfaResetComplete />} />
        <Route path="/login" element={<LoginNotice />} />
      </Routes>
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
}

async function fillCode(
  user: ReturnType<typeof userEvent.setup>,
  field: string,
  code: string,
) {
  for (const [i, char] of code.split("").entries()) {
    await user.type(
      screen.getByLabelText(`${field} character ${i + 1} of ${code.length}`),
      char,
    );
  }
}

describe("MfaResetComplete", () => {
  it("says the codes are invalid when the server refuses the reset", async () => {
    server.use(
      http.put("*/api/user/mfa/reset/:userId", () =>
        HttpResponse.json({}, { status: 403 }),
      ),
    );
    const user = userEvent.setup();
    renderPage();

    await fillCode(user, "Main Email Code", "ABCDE");
    await fillCode(user, "Recovery Email Code", "FGHIJ");
    await user.click(screen.getByRole("button", { name: "Reset MFA" }));

    expect(
      await screen.findByText(
        "Invalid verification codes. Three wrong attempts cancel the codes, so request a new reset if this keeps failing.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/^Login/)).not.toBeInTheDocument();
  });

  it("resets MFA and sends the user to sign in with the password", async () => {
    server.use(
      http.put(
        "*/api/user/mfa/reset/:userId",
        () => new HttpResponse(null, { status: 200 }),
      ),
    );
    useAuthStore.setState({ mfaToken: "pending-mfa-token" });
    const user = userEvent.setup();
    renderPage();

    await fillCode(user, "Main Email Code", "ABCDE");
    await fillCode(user, "Recovery Email Code", "FGHIJ");
    await user.click(screen.getByRole("button", { name: "Reset MFA" }));

    expect(
      await screen.findByText(
        "Login after sign-out: MFA is off. Sign in with your password.",
      ),
    ).toBeInTheDocument();
    expect(useAuthStore.getState().mfaToken).toBeNull();
  });

  it("keeps the entered codes when history goes back to a link without an id and forward again", async () => {
    const user = userEvent.setup();
    render(
      <MemoryRouter
        initialEntries={["/reset-mfa", "/reset-mfa?id=user-1"]}
        initialIndex={1}
      >
        <HistoryButtons />
        <Routes>
          <Route path="/reset-mfa" element={<MfaResetComplete />} />
        </Routes>
      </MemoryRouter>,
      { wrapper: createTestWrapper() },
    );

    await fillCode(user, "Main Email Code", "ABCDE");
    await user.click(screen.getByRole("button", { name: "Back" }));
    expect(await screen.findByText("Invalid Reset Link")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Forward" }));

    expect(
      await screen.findByLabelText("Main Email Code character 5 of 5"),
    ).toHaveValue("E");
    expect(
      screen.getByLabelText("Main Email Code character 1 of 5"),
    ).toHaveValue("A");
  });
});

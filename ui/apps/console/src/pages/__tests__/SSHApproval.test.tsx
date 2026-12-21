import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { Routes, Route } from "react-router-dom";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { mockNamespace, mockSshApproval } from "@/tests/factories";
import { server, jsonWithTotal } from "@/tests/msw";
import { seedAuthStore, VALID_JWT } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import SSHApproval from "../SSHApproval";

function setApproval(overrides: Parameters<typeof mockSshApproval>[0] = {}) {
  server.use(
    http.get("*/api/ssh-approvals/:code", () =>
      HttpResponse.json(mockSshApproval(overrides)),
    ),
  );
}

function renderAt(path: string) {
  return render(
    <Routes>
      <Route
        path="/ssh-identities/new/:code"
        element={<SSHApproval flow="new" />}
      />
      <Route
        path="/ssh-identities/confirm/:code"
        element={<SSHApproval flow="confirm" />}
      />
    </Routes>,
    { wrapper: createTestWrapper({ initialEntries: [path] }) },
  );
}

describe("SSHApproval", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    seedAuthStore();
    server.use(
      http.get("*/api/namespaces", () => jsonWithTotal([mockNamespace()])),
      http.get("*/api/auth/token/:tenant", () =>
        HttpResponse.json({ token: VALID_JWT }),
      ),
      http.get("*/api/ssh-approvals/:code", () =>
        HttpResponse.json(mockSshApproval()),
      ),
      http.post(
        "*/api/ssh-approvals/:code/confirm",
        () => new HttpResponse(null, { status: 204 }),
      ),
      http.post(
        "*/api/ssh-approvals/:code/reject",
        () => new HttpResponse(null, { status: 204 }),
      ),
      http.post(
        "*/api/web-terminal/reauth",
        () => new HttpResponse(null, { status: 204 }),
      ),
    );
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("asks to add the key, and names the account and namespace it lands in", async () => {
    setApproval();

    renderAt("/ssh-identities/new/WXYZ2K7Q");

    expect(
      await screen.findByText(/add this ssh key to your identities/i),
    ).toBeInTheDocument();
    expect(screen.getByText("Admin User")).toBeInTheDocument();
    expect(screen.getByText("my-namespace")).toBeInTheDocument();
    expect(screen.getByText("SHA256:abc")).toBeInTheDocument();
  });

  it("asks to let a connection sign in with the key its AI client asked for", async () => {
    setApproval({
      kind: "api-key",
      api_key_name: "claude",
      sshid: "",
      device_name: "",
      username: "",
    });

    renderAt("/ssh-identities/new/WXYZ2K7Q");

    expect(
      await screen.findByText(/let the connection claude sign in to devices/i),
    ).toBeInTheDocument();
    expect(screen.getByText("SHA256:abc")).toBeInTheDocument();
    expect(screen.queryByText("Admin User")).not.toBeInTheDocument();
  });

  it("allows a connection's key at once, with no code to type", async () => {
    setApproval({ kind: "api-key", api_key_name: "claude" });
    server.use(
      http.post("*/api/ssh-approvals/:code/confirm", () =>
        HttpResponse.json({ confirmation_code: "" }),
      ),
    );
    const user = userEvent.setup();

    renderAt("/ssh-identities/new/WXYZ2K7Q");
    await user.click(await screen.findByRole("button", { name: /allow key/i }));

    expect(
      await screen.findByText(/claude can sign in with this key now/i),
    ).toBeInTheDocument();
    expect(screen.queryByText(/confirmation code/i)).not.toBeInTheDocument();
  });

  it.each([
    [403, /ask an administrator or the owner/i],
    [409, /already holds this key/i],
  ])(
    "says why allowing a connection's key failed with %i",
    async (status, message) => {
      setApproval({ kind: "api-key", api_key_name: "claude" });
      server.use(
        http.post("*/api/ssh-approvals/:code/confirm", () =>
          HttpResponse.json({ message: "refused" }, { status }),
        ),
      );
      const user = userEvent.setup();

      renderAt("/ssh-identities/new/WXYZ2K7Q");
      await user.click(
        await screen.findByRole("button", { name: /allow key/i }),
      );

      expect(await screen.findByText(message)).toBeInTheDocument();
    },
  );

  it("asks for a new request, or a new connection, when a connection's key request or the connection expired", async () => {
    setApproval({ kind: "api-key", api_key_name: "claude" });
    server.use(
      http.post("*/api/ssh-approvals/:code/confirm", () =>
        HttpResponse.json({ message: "gone" }, { status: 404 }),
      ),
    );
    const user = userEvent.setup();

    renderAt("/ssh-identities/new/WXYZ2K7Q");
    await user.click(await screen.findByRole("button", { name: /allow key/i }));

    expect(
      await screen.findByText(/ask the ai client to request the key again/i),
    ).toBeInTheDocument();
    expect(screen.getByText(/register a new connection/i)).toBeInTheDocument();
    expect(
      screen.queryByText(/start the ssh login again/i),
    ).not.toBeInTheDocument();
  });

  it("asks to re-authenticate, and says the window covers more than this login", async () => {
    setApproval({ kind: "reauth", reauth_period: 43200 });

    renderAt("/ssh-identities/confirm/WXYZ2K7Q");

    expect(
      await screen.findByText(/re-authenticate to continue/i),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/won't ask for the next 12 hours/i),
    ).toBeInTheDocument();
    expect(screen.queryByText(/added to/i)).not.toBeInTheDocument();
  });

  it("says nothing about a window when the policy asks every time", async () => {
    setApproval({ kind: "reauth", reauth_period: 0 });

    renderAt("/ssh-identities/confirm/WXYZ2K7Q");

    expect(
      await screen.findByText(/re-authenticate to continue/i),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(/won't ask for the next/i),
    ).not.toBeInTheDocument();
  });

  it("redirects a reauth code opened on the add route", async () => {
    setApproval({ kind: "reauth" });

    renderAt("/ssh-identities/new/WXYZ2K7Q");

    expect(
      await screen.findByText(/re-authenticate to continue/i),
    ).toBeInTheDocument();
  });

  it("redirects an identity code opened on the reauth route", async () => {
    setApproval();

    renderAt("/ssh-identities/confirm/WXYZ2K7Q");

    expect(
      await screen.findByText(/add this ssh key to your identities/i),
    ).toBeInTheDocument();
  });

  it("confirms the request and reports the outcome", async () => {
    const user = userEvent.setup();
    setApproval();
    renderAt("/ssh-identities/new/WXYZ2K7Q");

    await user.click(await screen.findByRole("button", { name: /add key/i }));

    expect(await screen.findByText("Approved")).toBeInTheDocument();
    expect(
      await screen.findByText(/joins your ssh identities once/i),
    ).toBeInTheDocument();
  });

  it("rejects the request and reports the outcome", async () => {
    const user = userEvent.setup();
    setApproval();
    renderAt("/ssh-identities/new/WXYZ2K7Q");

    await user.click(await screen.findByRole("button", { name: /reject/i }));

    expect(await screen.findByText("Rejected")).toBeInTheDocument();
  });

  it("reads a 404 as an expired request", async () => {
    server.use(
      http.get("*/api/ssh-approvals/:code", () =>
        HttpResponse.json({}, { status: 404 }),
      ),
    );

    renderAt("/ssh-identities/new/WXYZ2K7Q");

    expect(await screen.findByText("Request expired")).toBeInTheDocument();
  });

  it("keeps the factor out of sight until the login has been reviewed", async () => {
    const user = userEvent.setup();
    setApproval({ kind: "reauth" });

    renderAt("/ssh-identities/confirm/WXYZ2K7Q");
    await screen.findByText(/re-authenticate to continue/i);

    expect(
      screen.queryByLabelText(/account password/i),
    ).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /continue/i }));
    expect(
      await screen.findByLabelText(/account password/i),
    ).toBeInTheDocument();
  });

  it("goes back to the details without deciding anything", async () => {
    const user = userEvent.setup();
    setApproval({ kind: "reauth" });

    renderAt("/ssh-identities/confirm/WXYZ2K7Q");
    await screen.findByText(/re-authenticate to continue/i);
    await user.click(screen.getByRole("button", { name: /continue/i }));

    await user.click(screen.getByRole("button", { name: /back/i }));

    expect(
      await screen.findByText(/re-authenticate to continue/i),
    ).toBeInTheDocument();
    expect(
      screen.queryByLabelText(/account password/i),
    ).not.toBeInTheDocument();
    expect(screen.queryByText(/re-authenticated/i)).not.toBeInTheDocument();
  });

  it("names the lockout a wrong password starts", async () => {
    server.use(
      http.post("*/api/web-terminal/reauth", () =>
        HttpResponse.json(
          { message: "too many wrong attempts" },
          {
            status: 429,
            headers: {
              "X-Account-Lockout": String(Math.floor(Date.now() / 1000) + 270),
            },
          },
        ),
      ),
    );
    const user = userEvent.setup();
    setApproval({ kind: "reauth" });

    renderAt("/ssh-identities/confirm/WXYZ2K7Q");
    await screen.findByText(/re-authenticate to continue/i);
    await user.click(screen.getByRole("button", { name: /continue/i }));

    await user.type(await screen.findByLabelText(/account password/i), "wrong");
    await user.click(screen.getByRole("button", { name: /re-authenticate/i }));

    expect(
      await screen.findByText(
        "Too many wrong attempts. Try again in 4 minutes.",
      ),
    ).toBeInTheDocument();
  });

  it("proves the password and reports the login released", async () => {
    const user = userEvent.setup();
    setApproval({ kind: "reauth" });

    renderAt("/ssh-identities/confirm/WXYZ2K7Q");
    await screen.findByText(/re-authenticate to continue/i);
    await user.click(screen.getByRole("button", { name: /continue/i }));

    await user.type(
      await screen.findByLabelText(/account password/i),
      "hunter2",
    );
    await user.click(screen.getByRole("button", { name: /re-authenticate/i }));

    expect(await screen.findByText(/re-authenticated/i)).toBeInTheDocument();
  });

  it("sends a provider account without MFA to enable it instead of asking for a password", async () => {
    const user = userEvent.setup();
    seedAuthStore({ origin: "external", mfaEnabled: false });
    setApproval({ kind: "reauth" });

    renderAt("/ssh-identities/confirm/WXYZ2K7Q");
    await screen.findByText(/re-authenticate to continue/i);
    await user.click(screen.getByRole("button", { name: /continue/i }));

    expect(
      await screen.findByRole("link", { name: /enable mfa/i }),
    ).toHaveAttribute("href", "/account/security");
    expect(
      screen.queryByLabelText(/account password/i),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /re-authenticate/i }),
    ).toBeDisabled();
  });

  it("tells a SAML user the provider failed, and opens a new popup on retry", async () => {
    const user = userEvent.setup();
    seedAuthStore({ origin: "saml" });
    setApproval({ kind: "reauth" });
    server.use(
      http.get("*/api/user/saml/reauth", () =>
        HttpResponse.json({ url: "https://idp.test/sso" }),
      ),
    );
    const popup = vi.spyOn(window, "open").mockReturnValue({} as Window);

    renderAt("/ssh-identities/confirm/WXYZ2K7Q");
    await screen.findByText(/re-authenticate to continue/i);
    await user.click(screen.getByRole("button", { name: /continue/i }));
    await user.click(
      await screen.findByRole("button", { name: /re-authenticate/i }),
    );
    await vi.waitFor(() => expect(popup).toHaveBeenCalledTimes(1));

    act(() => {
      window.dispatchEvent(
        new MessageEvent("message", {
          data: { type: "sso-reauth-error" },
          origin: window.location.origin,
        }),
      );
    });

    expect(
      await screen.findByText(
        "Re-authentication with your provider failed. Please try again.",
      ),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /re-authenticate/i }));
    await vi.waitFor(() => expect(popup).toHaveBeenCalledTimes(2));
  });

  it("leaves the add-key flow at a single step", async () => {
    setApproval();

    renderAt("/ssh-identities/new/WXYZ2K7Q");
    await screen.findByText(/add this ssh key/i);

    expect(
      screen.getByRole("button", { name: /add key/i }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /continue/i }),
    ).not.toBeInTheDocument();
  });
});

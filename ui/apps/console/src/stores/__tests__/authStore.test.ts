import { http, HttpResponse } from "msw";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { mockUserAuth } from "@/tests/factories";
import { server } from "@/tests/msw";
import { VALID_JWT } from "@/tests/seedAuthStore";
import {
  confirmationPasswordFor,
  rememberConfirmationPassword,
} from "@/utils/confirmationPassword";
import { MfaTokenMissingError } from "../authErrors";
import { authSessionKey, authSessionVersion } from "../authSession";
import { useAuthStore } from "../authStore";
import { useTerminalStore } from "../terminalStore";
import { namespaceTab, useWorkspaceTabsStore } from "../workspaceTabsStore";

beforeEach(() => {
  useAuthStore.setState({
    token: null,
    user: null,
    userId: null,
    email: null,
    username: null,
    origin: null,
    recoveryEmail: null,
    tenant: null,
    role: null,
    name: null,
    mfaEnabled: false,
    mfaToken: null,
    mfaRecoveryExpiry: null,
    isAdmin: false,
  });
});

afterEach(() => {
  vi.unstubAllGlobals();
});

async function reloadedStores() {
  vi.resetModules();
  const { useAuthStore: auth } = await import("../authStore");
  const { useTerminalStore: terminals } = await import("../terminalStore");
  return { auth, terminals };
}

function startedTerminal(terminals: typeof useTerminalStore) {
  terminals.getState().open({
    deviceUid: "dev-1",
    deviceName: "dev-1",
    username: "root",
    password: "",
  });
  const { id } = terminals.getState().sessions[0];
  terminals.getState().setSessionUid(id, "uid-1");
}

describe("authStore", () => {
  describe("login", () => {
    it("sets token and user data on success", async () => {
      server.use(
        http.post("*/api/login", () => HttpResponse.json(mockUserAuth())),
      );

      await useAuthStore.getState().login("admin", "password");

      const state = useAuthStore.getState();
      expect(state.token).toBe(VALID_JWT);
      expect(state.user).toBe("admin");
      expect(state.userId).toBe("user-123");
      expect(state.email).toBe("admin@test.com");
      expect(state.tenant).toBe("tenant-456");
    });

    it("forgets a password remembered for a confirmation that did not happen", async () => {
      server.use(
        http.post("*/api/login", () => HttpResponse.json(mockUserAuth())),
      );
      rememberConfirmationPassword("admin", "password");

      await useAuthStore.getState().login("admin", "password");

      expect(confirmationPasswordFor("admin")).toBe("");
    });

    it("re-throws error on failure", async () => {
      server.use(
        http.post("*/api/login", () => HttpResponse.json({}, { status: 401 })),
      );

      await expect(
        useAuthStore.getState().login("admin", "wrong"),
      ).rejects.toThrow();

      expect(useAuthStore.getState().token).toBeNull();
    });

    it("re-throws on 403 (Login page handles redirect)", async () => {
      server.use(
        http.post("*/api/login", () => HttpResponse.json({}, { status: 403 })),
      );

      await expect(
        useAuthStore.getState().login("admin", "password"),
      ).rejects.toThrow();

      expect(useAuthStore.getState().token).toBeNull();
    });

    it("clears mfaToken at start of login to prevent stale token reuse", async () => {
      useAuthStore.setState({ mfaToken: "stale-mfa-token" });

      let mfaTokenDuringRequest: string | null = "not-checked";
      server.use(
        http.post("*/api/login", () => {
          mfaTokenDuringRequest = useAuthStore.getState().mfaToken;
          return HttpResponse.json(mockUserAuth());
        }),
      );

      await useAuthStore.getState().login("admin", "password");

      expect(mfaTokenDuringRequest).toBeNull();
    });

    it("detects MFA requirement when interceptor sets mfaToken before reject", async () => {
      server.use(
        http.post("*/api/login", () =>
          HttpResponse.json(
            {},
            {
              status: 401,
              headers: { "x-mfa-token": "mfa-temp-token" },
            },
          ),
        ),
      );

      await useAuthStore.getState().login("admin", "password");

      const state = useAuthStore.getState();
      expect(state.user).toBe("admin");
      expect(state.mfaEnabled).toBe(true);
    });
  });

  describe("logout", () => {
    it("forgets a password remembered for a confirmation that did not happen", () => {
      rememberConfirmationPassword("admin", "password");

      useAuthStore.getState().logout();

      expect(confirmationPasswordFor("admin")).toBe("");
    });

    it("resets all state to initial values", () => {
      useAuthStore.setState({
        token: "jwt",
        user: "admin",
        userId: "123",
        email: "a@b.com",
        tenant: "t",
        role: "owner",
        name: "Admin",
      });

      useAuthStore.getState().logout();

      const state = useAuthStore.getState();
      expect(state.token).toBeNull();
      expect(state.user).toBeNull();
      expect(state.userId).toBeNull();
      expect(state.email).toBeNull();
      expect(state.tenant).toBeNull();
      expect(state.role).toBeNull();
      expect(state.name).toBeNull();
    });

    it("closes the context tabs, so the next user does not see the last one's namespaces", () => {
      useWorkspaceTabsStore.setState({
        tabs: [namespaceTab("tenant-a", "acme")],
      });

      useAuthStore.getState().logout();

      expect(useWorkspaceTabsStore.getState().tabs).toEqual([]);
    });

    it("forgets the terminals a reload of this tab would bring back", async () => {
      startedTerminal(useTerminalStore);

      useAuthStore.getState().logout();

      const { terminals } = await reloadedStores();
      expect(terminals.getState().sessions).toEqual([]);
    });

    it("keeps this tab's terminals across a reload for the account still signed in", async () => {
      useAuthStore.setState({ token: VALID_JWT, userId: "user-a" });
      startedTerminal(useTerminalStore);

      const reloaded = await reloadedStores();

      expect(reloaded.terminals.getState().sessions).toHaveLength(1);
    });

    it("does not give this tab's terminals to the next account once theirs signs out in another tab", async () => {
      server.use(
        http.post("*/api/login", () => HttpResponse.json(mockUserAuth())),
      );
      useAuthStore.setState({ token: VALID_JWT, userId: "user-a" });
      startedTerminal(useTerminalStore);
      localStorage.removeItem(authSessionKey);

      const reloaded = await reloadedStores();
      await reloaded.auth.getState().login("someone-else", "password");

      expect(reloaded.terminals.getState().sessions).toEqual([]);
    });

    it("does not bring this tab's terminals back signed out once their account signs out in another tab", async () => {
      useAuthStore.setState({ token: VALID_JWT, userId: "user-a" });
      startedTerminal(useTerminalStore);
      localStorage.removeItem(authSessionKey);
      useTerminalStore.getState().minimizeAll();

      const { terminals } = await reloadedStores();

      expect(terminals.getState().sessions).toEqual([]);
    });

    it("does not give this tab's terminals to the account another tab signed in", async () => {
      useAuthStore.setState({ token: VALID_JWT, userId: "user-a" });
      startedTerminal(useTerminalStore);
      localStorage.setItem(
        authSessionKey,
        JSON.stringify({
          state: { token: VALID_JWT, userId: "user-b" },
          version: authSessionVersion,
        }),
      );
      useTerminalStore.getState().minimizeAll();

      const { terminals } = await reloadedStores();

      expect(terminals.getState().sessions).toEqual([]);
    });

    it("clears a handed-over sign-out, so the next session's 401s end it again", () => {
      useAuthStore.setState({ token: "jwt" });
      useAuthStore.setState({ signOutHandedOver: true });

      useAuthStore.getState().logout();
      useAuthStore.setState({ token: "next-jwt" });

      expect(useAuthStore.getState().isFromAbandonedSession("next-jwt")).toBe(
        false,
      );
    });

    it("closes the open recordings, whose output belongs to the user leaving", () => {
      useTerminalStore.getState().openRecording({
        id: "session-1",
        sessionUid: "session-1",
        seat: 0,
        title: "dev",
        logs: "cast",
        filename: "dev.cast",
        recorded: true,
      });

      useAuthStore.getState().logout();

      expect(useTerminalStore.getState().recordings).toEqual([]);
    });

    describe("Chatwoot cleanup", () => {
      afterEach(() => {
        delete window.$chatwoot;
      });

      it("calls toggle('close') then reset() when window.$chatwoot is set", () => {
        const toggle = vi.fn();
        const reset = vi.fn();
        window.$chatwoot = {
          toggle,
          reset,
          setUser: vi.fn(),
          setCustomAttributes: vi.fn(),
          setConversationCustomAttributes: vi.fn(),
          deleteCustomAttribute: vi.fn(),
        };

        useAuthStore.getState().logout();

        expect(toggle).toHaveBeenCalledWith("close");
        expect(reset).toHaveBeenCalled();
        const toggleOrder = toggle.mock.invocationCallOrder[0];
        const resetOrder = reset.mock.invocationCallOrder[0];
        expect(toggleOrder).toBeLessThan(resetOrder);
      });

      it("does not throw when window.$chatwoot is undefined", () => {
        delete window.$chatwoot;
        expect(() => useAuthStore.getState().logout()).not.toThrow();
      });

      it("still clears auth state even when window.$chatwoot.reset throws", () => {
        window.$chatwoot = {
          toggle: vi.fn(),
          reset: vi.fn(() => {
            throw new Error("widget error");
          }),
          setUser: vi.fn(),
          setCustomAttributes: vi.fn(),
          setConversationCustomAttributes: vi.fn(),
          deleteCustomAttribute: vi.fn(),
        };

        useAuthStore.setState({ token: "jwt", user: "admin" });

        expect(() => useAuthStore.getState().logout()).not.toThrow();

        expect(useAuthStore.getState().token).toBeNull();
        expect(useAuthStore.getState().user).toBeNull();
      });
    });
  });

  describe("setSession", () => {
    it("updates token, tenant, and role", () => {
      useAuthStore.getState().setSession({
        token: "new-jwt",
        tenant: "new-tenant",
        role: "administrator",
      });

      const state = useAuthStore.getState();
      expect(state.token).toBe("new-jwt");
      expect(state.tenant).toBe("new-tenant");
      expect(state.role).toBe("administrator");
    });

    it("preserves existing role when not provided", () => {
      useAuthStore.setState({ role: "owner" });

      useAuthStore
        .getState()
        .setSession({ token: "new-jwt", tenant: "new-tenant" });

      expect(useAuthStore.getState().role).toBe("owner");
    });

    it("clears the stored role when given an explicit null role", () => {
      useAuthStore.setState({ role: "owner" });

      useAuthStore
        .getState()
        .setSession({ token: "new-jwt", tenant: "new-tenant", role: null });

      expect(useAuthStore.getState().role).toBeNull();
    });
  });

  describe("fetchUser", () => {
    it("updates user data from API", async () => {
      server.use(
        http.get("*/api/auth/user", () =>
          HttpResponse.json(
            mockUserAuth({
              user: "admin",
              email: "admin@test.com",
              recovery_email: "backup@test.com",
              name: "Admin User",
            }),
          ),
        ),
      );

      await useAuthStore.getState().fetchUser();

      const state = useAuthStore.getState();
      expect(state.username).toBe("admin");
      expect(state.email).toBe("admin@test.com");
      expect(state.recoveryEmail).toBe("backup@test.com");
      expect(state.name).toBe("Admin User");
    });

    it("maps the SSO origin into the store", async () => {
      server.use(
        http.get("*/api/auth/user", () =>
          HttpResponse.json(mockUserAuth({ origin: "saml" })),
        ),
      );

      await useAuthStore.getState().fetchUser();

      expect(useAuthStore.getState().origin).toBe("saml");
    });

    it("leaves the onboarding survey to sign-in, so a session never starts it mid-visit", async () => {
      useAuthStore.setState({ onboardingSurvey: null });
      server.use(
        http.get("*/api/auth/user", () =>
          HttpResponse.json(mockUserAuth({ onboarding_survey: "pending" })),
        ),
      );

      await useAuthStore.getState().fetchUser();

      expect(useAuthStore.getState().onboardingSurvey).toBeNull();
    });

    it("silently ignores errors (interceptor handles redirect)", async () => {
      vi.stubGlobal("location", { href: "", pathname: "/", search: "" });
      server.use(
        http.get("*/api/auth/user", () =>
          HttpResponse.json({}, { status: 401 }),
        ),
      );

      await useAuthStore.getState().fetchUser();

      expect(window.location.href).toBe("/login");
    });
  });

  describe("loginWithToken", () => {
    it("maps the SSO origin into the store", async () => {
      server.use(
        http.get("*/api/auth/user", () =>
          HttpResponse.json(mockUserAuth({ origin: "saml" })),
        ),
      );

      await useAuthStore.getState().loginWithToken(VALID_JWT);

      expect(useAuthStore.getState().origin).toBe("saml");
    });

    it("keeps the token it was given and takes the account from the response", async () => {
      server.use(
        http.get("*/api/auth/user", () =>
          HttpResponse.json(
            mockUserAuth({
              token: "a-newly-minted-token",
              onboarding_survey: "pending",
            }),
          ),
        ),
      );

      await useAuthStore.getState().loginWithToken(VALID_JWT);

      const state = useAuthStore.getState();
      expect(state.token).toBe(VALID_JWT);
      expect(state.userId).toBe("user-123");
      expect(state.onboardingSurvey).toBe("pending");
    });

    it("signs the previous session out entirely when the account cannot be read", async () => {
      server.use(
        http.get(
          "*/api/auth/user",
          () => new HttpResponse(null, { status: 500 }),
        ),
      );
      useWorkspaceTabsStore.setState({
        tabs: [namespaceTab("tenant-a", "acme")],
      });

      await expect(
        useAuthStore.getState().loginWithToken(VALID_JWT),
      ).rejects.toThrow();

      expect(useAuthStore.getState().token).toBeNull();
      expect(useWorkspaceTabsStore.getState().tabs).toEqual([]);
    });
  });

  describe("partialize (persistence)", () => {
    it("only persists the expected fields", () => {
      const store = useAuthStore as unknown as {
        persist: { getOptions: () => { partialize: (s: unknown) => unknown } };
      };
      const partialize = store.persist.getOptions().partialize;

      const full = {
        token: "jwt",
        user: "admin",
        userId: "123",
        email: "a@b.com",
        origin: "saml",
        tenant: "t",
        role: "owner",
        name: "Admin",
        username: "admin",
        recoveryEmail: "r@b.com",
        mfaEnabled: true,
        mfaToken: "mfa-temp-token",
        mfaRecoveryExpiry: "1234567890",
        signOutHandedOver: true,
      };

      const persisted = partialize(full) as Record<string, unknown>;

      expect(persisted).toEqual({
        token: "jwt",
        user: "admin",
        userId: "123",
        email: "a@b.com",
        origin: "saml",
        tenant: "t",
        role: "owner",
        name: "Admin",
        mfaEnabled: true,
      });

      expect(persisted).not.toHaveProperty("username");
      expect(persisted).not.toHaveProperty("recoveryEmail");

      expect(persisted).not.toHaveProperty("mfaToken");
      expect(persisted).not.toHaveProperty("mfaRecoveryExpiry");
      expect(persisted).not.toHaveProperty("signOutHandedOver");
    });
  });

  describe("loginWithMfa", () => {
    beforeEach(() => {
      useAuthStore.setState({
        mfaToken: "mfa-temp-token-123",
        user: "admin",
      });
    });

    it("completes MFA login with valid code", async () => {
      server.use(
        http.post("*/api/user/mfa/auth", () =>
          HttpResponse.json(mockUserAuth()),
        ),
      );

      await useAuthStore.getState().loginWithMfa("123456");

      const state = useAuthStore.getState();
      expect(state.token).toBe(VALID_JWT);
      expect(state.mfaToken).toBeNull();
      expect(state.mfaEnabled).toBe(true);
    });

    it("throws MfaTokenMissingError without the password step's MFA token", async () => {
      useAuthStore.setState({ mfaToken: null });

      await expect(
        useAuthStore.getState().loginWithMfa("123456"),
      ).rejects.toBeInstanceOf(MfaTokenMissingError);
    });

    it("throws the API error and keeps the MFA token on an invalid code", async () => {
      server.use(
        http.post("*/api/user/mfa/auth", () =>
          HttpResponse.json({}, { status: 401 }),
        ),
      );

      await expect(
        useAuthStore.getState().loginWithMfa("999999"),
      ).rejects.toMatchObject({ status: 401 });
      expect(useAuthStore.getState().mfaToken).toBe("mfa-temp-token-123");
    });
  });

  describe("recoverWithCode", () => {
    beforeEach(() => {
      useAuthStore.setState({
        mfaToken: "mfa-temp-token",
        user: "admin",
      });
    });

    it("completes the password step with a recovery code in place of the TOTP code", async () => {
      const futureExpiry = Math.floor(Date.now() / 1000) + 3600;
      let body: unknown;
      server.use(
        http.post("*/api/user/mfa/recover", async ({ request }) => {
          body = await request.json();
          return HttpResponse.json(mockUserAuth({ token: "recovered-jwt" }), {
            headers: { "x-expires-at": futureExpiry.toString() },
          });
        }),
      );

      await useAuthStore.getState().recoverWithCode("recovery-code-abc");

      expect(body).toEqual({
        token: "mfa-temp-token",
        recovery_code: "recovery-code-abc",
      });
      const state = useAuthStore.getState();
      expect(state.token).toBe("recovered-jwt");
      expect(state.mfaRecoveryExpiry).toBe(futureExpiry);
    });

    it("clears mfaToken on successful recovery to prevent stale token re-use", async () => {
      const futureExpiry = Math.floor(Date.now() / 1000) + 3600;
      server.use(
        http.post("*/api/user/mfa/recover", () =>
          HttpResponse.json(mockUserAuth({ token: "recovered-jwt" }), {
            headers: { "x-expires-at": futureExpiry.toString() },
          }),
        ),
      );

      await useAuthStore.getState().recoverWithCode("recovery-code-abc");

      expect(useAuthStore.getState().mfaToken).toBeNull();
    });

    it("throws without the password step's MFA token", async () => {
      useAuthStore.setState({ mfaToken: null });

      await expect(
        useAuthStore.getState().recoverWithCode("recovery-code"),
      ).rejects.toBeInstanceOf(MfaTokenMissingError);
    });

    it("throws the API error on an invalid recovery code", async () => {
      server.use(
        http.post("*/api/user/mfa/recover", () =>
          HttpResponse.json({}, { status: 403 }),
        ),
      );

      await expect(
        useAuthStore.getState().recoverWithCode("invalid-code"),
      ).rejects.toMatchObject({ status: 403 });
    });
  });

  describe("updateMfaStatus", () => {
    it("updates MFA enabled status", () => {
      useAuthStore.getState().updateMfaStatus(true);

      expect(useAuthStore.getState().mfaEnabled).toBe(true);
    });

    it("can disable MFA status", () => {
      useAuthStore.setState({ mfaEnabled: true });

      useAuthStore.getState().updateMfaStatus(false);

      expect(useAuthStore.getState().mfaEnabled).toBe(false);
    });
  });

  describe("login with mfa field", () => {
    it("sets mfaEnabled true when server reports mfa: true", async () => {
      server.use(
        http.post("*/api/login", () =>
          HttpResponse.json(mockUserAuth({ mfa: true })),
        ),
      );

      await useAuthStore.getState().login("admin", "password");

      expect(useAuthStore.getState().mfaEnabled).toBe(true);
    });

    it("sets mfaEnabled false when mfa is false", async () => {
      server.use(
        http.post("*/api/login", () => HttpResponse.json(mockUserAuth())),
      );

      await useAuthStore.getState().login("admin", "password");

      expect(useAuthStore.getState().mfaEnabled).toBe(false);
    });
  });
});

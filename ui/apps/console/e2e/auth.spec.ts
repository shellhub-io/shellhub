import { randomUUID } from "node:crypto";
import { expect } from "@playwright/test";
import { listNamespaceMembers, removeNamespaceMember } from "@/client";
import { buildRequestContext, expectStatus, invite, loginAs } from "./api";
import { accountLockoutBaseMs, adminUser, isCloud, isEnterprise } from "./env";
import {
  activeViewTab,
  signIn,
  fillLoginForm,
  directMembershipReason,
  inviteConfirmationReason,
  signUpFromInvite,
  createTeamWithMember,
  signOut,
} from "./helpers";
import { password, buildShortId, createNamespace, createUser } from "./seed";
import { test } from "./test";

test.describe("authentication", () => {
  test("rejects invalid credentials", async ({ page }) => {
    await signIn(page, "e2e-nobody", "wrong-password");

    await expect(page.getByText("Invalid login credentials")).toBeVisible();
    await expect(page).toHaveURL(/\/login$/);
  });

  test("signs out", async ({ page }) => {
    await signIn(page, adminUser.username, adminUser.password);
    await expect(page).toHaveURL(/\/dashboard$/);

    await signOut(page, adminUser.username);

    await page.goto("/dashboard");
    await expect(page).toHaveURL(/\/login\?redirect=%2Fdashboard$/);
  });
});

test.describe("session ended on the server", () => {
  test("a removed member is logged out on the next request", async ({
    page,
  }) => {
    const { owner, member, tenant } = await createTeamWithMember("observer");
    await signIn(page, member.username, password);
    await expect(page).toHaveURL(/\/dashboard$/);
    await expect(page.getByText("No recent sessions")).toBeVisible();

    await removeNamespaceMember({
      ...buildRequestContext({ token: owner.token }),
      path: { tenant, uid: member.id },
    });
    const requestRejected = page.waitForResponse(
      (r) => r.url().includes("/api/") && r.status() === 401,
    );
    const signInPageReloaded = page.waitForEvent("load");
    await page.getByRole("link", { name: "Devices", exact: true }).click();

    await requestRejected;
    await signInPageReloaded;
    await expect(page).toHaveURL(/\/login\?redirect=%2Fdevices$/);
    await page.goto("/dashboard");
    await expect(page).toHaveURL(/\/login\?redirect=%2Fdashboard$/);
    await expectStatus(
      (opts) => listNamespaceMembers({ ...opts, path: { tenant } }),
      { token: member.token },
      401,
    );
  });
});

test.describe("account lockout", () => {
  test("locks out after 3 failed attempts and displays the server deadline", async ({
    page,
  }) => {
    const user = createUser("lockout");
    createNamespace(
      user.username,
      `ns-lockout-${buildShortId()}`,
      randomUUID(),
    );

    await page.goto("/login");
    const failLogin = async () => {
      const response = page.waitForResponse((r) =>
        r.url().includes("/api/login"),
      );
      await fillLoginForm(page, user.username, "wrong-password");
      return response;
    };
    await failLogin();
    await failLogin();
    const lockout = await failLogin();
    expect(lockout.status()).toBe(429);
    expect(Number(lockout.headers()["x-account-lockout"])).toBeGreaterThan(
      Date.now() / 1000,
    );

    await expect(
      page.getByText("Too many failed login attempts"),
    ).toBeVisible();
    await expect(page.getByText(/\d+ seconds?/)).toBeVisible({
      timeout: accountLockoutBaseMs,
    });
  });
});

test.describe("accept invitation", () => {
  let adminToken: string;
  let adminTenant: string;

  test.beforeAll(async () => {
    const auth = await loginAs(adminUser.username, adminUser.password);
    if (!auth.tenant) throw new Error(`${adminUser.username} has no namespace`);
    adminToken = auth.token;
    adminTenant = auth.tenant;
  });

  async function inviteUser() {
    const user = createUser("invitee");
    createNamespace(
      user.username,
      `ns-invitee-${buildShortId()}`,
      randomUUID(),
    );

    const { link } = await invite(adminToken, adminTenant, user.email);

    return { user, link };
  }

  test("existing user, logged in — accepts and switches namespace", async ({
    page,
  }) => {
    test.skip(isEnterprise, directMembershipReason);
    const { user, link } = await inviteUser();

    await signIn(page, user.username, password);
    await expect(page).toHaveURL(/\/dashboard$/);

    await page.goto(link);

    await page.getByRole("button", { name: "Accept" }).click();

    const dialog = page.getByRole("dialog", { name: "Accept Invitation" });
    await dialog.getByRole("button", { name: "Accept" }).click();

    await page.getByRole("button", { name: "Go to Dashboard" }).click();
    await expect(page).toHaveURL(/\/dashboard$/, { timeout: 15000 });
    await expect(activeViewTab(page)).toHaveAttribute(
      "title",
      adminUser.namespace,
    );
  });

  test("not logged in — redirected to login, then back", async ({ page }) => {
    test.skip(isEnterprise, directMembershipReason);
    const { user, link } = await inviteUser();

    await page.goto(link);
    await expect(page).toHaveURL(/\/login.*redirect/, { timeout: 10000 });

    await fillLoginForm(page, user.username, password);

    await expect(page).toHaveURL(/\/accept-invite/, { timeout: 10000 });
    await expect(page.getByRole("button", { name: "Accept" })).toBeVisible();
  });

  test("new user — sign-up form, create account + join", async ({ page }) => {
    test.skip(isCloud, inviteConfirmationReason);
    const id = buildShortId();
    const { link } = await invite(
      adminToken,
      adminTenant,
      `e2e-signup-${id}@e2e.test`,
    );

    await signUpFromInvite(page, link, `e2e-signup-${id}`);

    await expect(page.getByText(/you.re in/i)).toBeVisible({ timeout: 15000 });
  });
});

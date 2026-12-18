import { type Page, expect } from "@playwright/test";
import {
  deleteUserSession,
  getNamespaceToken,
  getUserInfo,
  getUserTokenAdmin,
  listUserSessions,
} from "@/client";
import { authSessionKey } from "@/stores/authSession";
import { buildRequestContext, expectStatus, loginAs } from "./api";
import { isEnterpriseOrCloud } from "./env";
import { createTeam, required, signIn, signOut } from "./helpers";
import { password } from "./seed";
import { test } from "./test";

async function storedToken(page: Page) {
  const stored = await page.evaluate(
    (key) => localStorage.getItem(key),
    authSessionKey,
  );
  const session = JSON.parse(required(stored, "a stored session")) as {
    state: { token: string | null };
  };
  return required(session.state.token, "a session token");
}

async function sessionsOf(token: string) {
  const { data } = await listUserSessions(buildRequestContext({ token }));
  return data;
}

async function endSetupSession(token: string) {
  const current = (await sessionsOf(token)).find((session) => session.current);
  await deleteUserSession({
    ...buildRequestContext({ token }),
    path: { id: required(current?.id, "the setup's session") },
  });
}

test.describe("browsers on Connected apps", () => {
  test("the browser that signed in is listed as this browser", async ({
    page,
  }) => {
    const { owner } = await createTeam();
    await endSetupSession(owner.token);
    await signIn(page, owner.username, password);
    await expect(page).toHaveURL(/\/dashboard$/);

    await page.goto("/account/connected-apps");

    const browsers = page.getByRole("list", { name: "Browsers" });
    await expect(browsers.getByRole("listitem")).toHaveCount(1);
    await expect(browsers.getByText("This browser")).toBeVisible();
  });

  test("signing out another browser cuts it off at its next request", async ({
    page,
    browser,
  }) => {
    const { owner } = await createTeam();
    await endSetupSession(owner.token);
    const otherContext = await browser.newContext();
    const other = await otherContext.newPage();
    await signIn(other, owner.username, password);
    await expect(other).toHaveURL(/\/dashboard$/);
    await signIn(page, owner.username, password);
    await expect(page).toHaveURL(/\/dashboard$/);

    await page.goto("/account/connected-apps");
    const browsers = page.getByRole("list", { name: "Browsers" });
    await expect(browsers.getByRole("listitem")).toHaveCount(2);
    await browsers.getByRole("button", { name: /^Sign out / }).click();
    await page
      .getByRole("dialog")
      .getByRole("button", { name: "Sign out" })
      .click();
    await expect(browsers.getByRole("listitem")).toHaveCount(1);

    await other.goto("/dashboard");
    await expect(other).toHaveURL(/\/login/);
    await otherContext.close();
  });

  test("signing out refuses the token the browser held", async ({ page }) => {
    const { owner } = await createTeam();
    await signIn(page, owner.username, password);
    await expect(page).toHaveURL(/\/dashboard$/);
    const token = await storedToken(page);

    await signOut(page, owner.username);

    await expect
      .poll(async () => {
        const { response } = await getUserInfo({
          ...buildRequestContext({ token }),
          throwOnError: false,
        });
        return response?.status;
      })
      .toBe(401);
  });
});

test.describe("the login routes", () => {
  test("answer as before and renew a token within its session", async () => {
    const { owner, tenant } = await createTeam();
    const { token } = await loginAs(owner.username, password);

    await expectStatus(getUserInfo, { token }, 200);
    const { data: renewed } = await getNamespaceToken({
      ...buildRequestContext({ token }),
      path: { tenant },
    });
    const renewedToken = required(renewed.token, "a renewed token");
    await expectStatus(getUserInfo, { token: renewedToken }, 200);

    const before = await sessionsOf(token);
    const after = await sessionsOf(renewedToken);
    expect(after.map(({ id }) => id)).toEqual(before.map(({ id }) => id));
    expect(after.filter(({ current }) => current)).toHaveLength(1);
  });
});

test.describe("support sessions", () => {
  test.skip(
    !isEnterpriseOrCloud,
    "only enterprise and cloud have an admin panel",
  );

  test("signing in as a user opens a support session the user can end", async () => {
    const target = await createTeam();
    const { id, token } = await loginAs(target.owner.username, password);
    const { owner: admin } = await createTeam({ admin: true });
    const { data } = await getUserTokenAdmin({
      ...buildRequestContext({ token: admin.token }),
      path: { id },
    });
    const support = required(data.token, "a support token");
    await expectStatus(getUserInfo, { token: support }, 200);

    const listed = await sessionsOf(token);
    const supportSession = listed.find(({ impersonated }) => impersonated);
    expect(supportSession).toBeDefined();

    await deleteUserSession({
      ...buildRequestContext({ token }),
      path: { id: required(supportSession?.id, "a support session") },
    });

    await expectStatus(getUserInfo, { token: support }, 401);
    await expectStatus(getUserInfo, { token }, 200);
  });
});

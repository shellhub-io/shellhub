import { type Page, expect } from "@playwright/test";
import { getByLabelText } from "@testing-library/dom";
import { getUserInfo, login, mfaRecover, requestResetMfa } from "@/client";
import { buildRequestContext, expectStatus, loginAs } from "./api";
import { isCloud, isCommunity } from "./env";
import {
  createTeam,
  emailDeliveryReason,
  fillLoginForm,
  mfaReason,
  signInAndOpen,
} from "./helpers";
import { readLatestEmail } from "./mail";
import {
  confirmMailedAddress,
  enableMFA,
  fillDigits,
  reachCodePrompt,
  setRecoveryEmail,
  signInWithMFA,
  totp,
} from "./mfa";
import { buildRandomEmail, password } from "./seed";
import { test } from "./test";

async function createMFAUser() {
  const { owner } = await createTeam();
  const { recoveryEmail, recoveryCodes, secret } = await enableMFA(owner.token);
  return { ...owner, recoveryEmail, recoveryCodes, secret };
}

async function confirmHeldRecoveryEmail(page: Page, recoveryEmail: string) {
  if (!isCloud) return;
  await expect(
    page.getByText(`We sent a confirmation link to ${recoveryEmail}`, {
      exact: false,
    }),
  ).toBeVisible();
  await page.getByRole("button", { name: "I opened the link" }).click();
  await expect(
    page.getByText(`Open the link we sent to ${recoveryEmail} first`, {
      exact: false,
    }),
  ).toBeVisible();
  await confirmMailedAddress(recoveryEmail);
  await page.getByRole("button", { name: "I opened the link" }).click();
}

async function openEnableMFA(page: Page, username: string) {
  await signInAndOpen(page, username, "/account/security");
  await page.getByRole("button", { name: "Enable MFA" }).click();
}

async function completeEnrollment(page: Page) {
  const saved = page.getByRole("checkbox", {
    name: "I have saved my recovery codes in a secure location",
  });
  await saved.press("Space");
  await expect(saved).toBeChecked();
  await page.getByRole("button", { name: "Next Step" }).click();
  await expect(page.getByRole("img", { name: "MFA QR code" })).toBeVisible();
  const secret = await page.getByLabel("Manual Entry Key").inputValue();
  await fillDigits(page, totp(secret));
  await page.getByRole("button", { name: "Verify & Enable" }).click();
  await expect(page.getByText("MFA Enabled Successfully!")).toBeVisible();
}

async function recoverWithCode(page: Page, username: string, code: string) {
  await reachCodePrompt(page, username);
  await page.getByRole("link", { name: "Use a recovery code" }).click();
  await page.getByLabel("Recovery Code").fill(code);
  await page.getByRole("button", { name: "Recover Account" }).click();
}

type MFAUser = Awaited<ReturnType<typeof createMFAUser>>;

async function passwordStep(username: string) {
  const { response } = await login({
    ...buildRequestContext(),
    throwOnError: false,
    body: { username, password },
  });
  const token = response?.headers.get("x-mfa-token");
  if (!token) throw new Error(`expected an MFA token for ${username}`);
  return token;
}

async function recoverThroughApi(username: string, code: string) {
  const { response } = await mfaRecover({
    ...buildRequestContext(),
    throwOnError: false,
    body: { token: await passwordStep(username), recovery_code: code },
  });
  return response?.status;
}

async function readMFA({ token }: { token: string }) {
  const { data } = await getUserInfo(buildRequestContext({ token }));
  return { enabled: data.mfa, recoveryEmail: data.recovery_email };
}

async function readMFAAfterReset(user: MFAUser) {
  await expectStatus(getUserInfo, { token: user.token }, 401);
  return readMFA(await loginAs(user.username, password));
}

async function readResetEmail(email: string) {
  const { body, link } = await readLatestEmail(email, "/reset-mfa");
  const code = getByLabelText(body, "MFA reset code").textContent?.trim();
  if (!code) throw new Error(`expected a reset code in the email to ${email}`);
  return { code, link };
}

async function readResetCodes(user: MFAUser) {
  const main = await readResetEmail(user.email);
  const recovery = await readResetEmail(user.recoveryEmail);
  return { main: main.code, recovery: recovery.code, link: main.link };
}

async function fillResetCodes(
  page: Page,
  codes: { main: string; recovery: string },
) {
  for (const [field, code] of [
    ["Main", codes.main],
    ["Recovery", codes.recovery],
  ]) {
    for (const [i, char] of code.split("").entries()) {
      await page
        .getByLabel(`${field} email code character ${i + 1} of 5`)
        .fill(char);
    }
  }
}

async function requestReset(user: MFAUser) {
  await requestResetMfa({
    ...buildRequestContext(),
    body: { identifier: user.username },
  });
  const { link, ...codes } = await readResetCodes(user);
  return { codes, path: link.path };
}

async function openDisableMFA(page: Page, user: MFAUser) {
  await signInWithMFA(page, user.username, user.secret);
  await page.goto("/account/security");
  await page.getByRole("button", { name: "Disable", exact: true }).click();
}

test.describe("MFA", () => {
  test.skip(isCommunity, mfaReason);

  test.describe("enrollment", () => {
    test("sets a recovery email, then verifies a code to enable MFA", async ({
      page,
    }) => {
      const { owner } = await createTeam();
      const recoveryEmail = buildRandomEmail("recovery");
      await openEnableMFA(page, owner.username);
      const generated = page.waitForResponse((r) =>
        r.url().endsWith("/api/user/mfa/generate"),
      );

      await page.getByLabel("Recovery Email").fill(recoveryEmail);
      await page.getByLabel("Current Password").fill(password);
      await page.getByRole("button", { name: "Save & Continue" }).click();
      await confirmHeldRecoveryEmail(page, recoveryEmail);
      const { recovery_codes: shownCodes } = (await (
        await generated
      ).json()) as { recovery_codes: string[] };
      expect(shownCodes).toHaveLength(6);
      for (const code of shownCodes) {
        await expect(page.getByText(code, { exact: true })).toBeVisible();
      }
      await completeEnrollment(page);
      await page.getByRole("button", { name: "Done" }).click();

      await expect(page.getByText("Enabled", { exact: true })).toBeVisible();
      expect(await readMFA(owner)).toEqual({ enabled: true, recoveryEmail });
      expect(await recoverThroughApi(owner.username, shownCodes[0])).toBe(200);
    });

    test("keeps the existing recovery email when confirmed", async ({
      page,
    }) => {
      const { owner } = await createTeam();
      const recoveryEmail = buildRandomEmail("recovery");
      await setRecoveryEmail(owner.token, recoveryEmail);
      await openEnableMFA(page, owner.username);

      await expect(
        page.getByText("Step 1: Confirm Recovery Email"),
      ).toBeVisible();
      await expect(page.getByText(recoveryEmail)).toBeVisible();
      await page.getByRole("button", { name: "Continue", exact: true }).click();
      await completeEnrollment(page);

      expect(await readMFA(owner)).toMatchObject({
        enabled: true,
        recoveryEmail,
      });
    });

    test("replaces the recovery email during setup", async ({ page }) => {
      const { owner } = await createTeam();
      await setRecoveryEmail(owner.token, buildRandomEmail("recovery"));
      const replacement = buildRandomEmail("replacement");
      await openEnableMFA(page, owner.username);

      await page
        .getByRole("button", { name: "Use a different recovery email" })
        .click();
      await page.getByLabel("Recovery Email").fill(replacement);
      await page.getByLabel("Current Password").fill(password);
      await page.getByRole("button", { name: "Save & Continue" }).click();
      await confirmHeldRecoveryEmail(page, replacement);
      await completeEnrollment(page);

      expect(await readMFA(owner)).toMatchObject({
        enabled: true,
        recoveryEmail: replacement,
      });
    });

    test("rejects the account's own email as the recovery email", async ({
      page,
    }) => {
      const { owner } = await createTeam();
      await openEnableMFA(page, owner.username);

      const saved = page.waitForResponse(
        (r) =>
          r.url().endsWith("/api/users") && r.request().method() === "PATCH",
      );
      await page.getByLabel("Recovery Email").fill(owner.email);
      await page.getByLabel("Current Password").fill(password);
      await page.getByRole("button", { name: "Save & Continue" }).click();

      expect((await saved).status()).toBe(400);
      await expect(
        page.getByText("Failed to save recovery email"),
      ).toBeVisible();
      await expect(page.getByText("Step 1: Set Recovery Email")).toBeVisible();
      expect(await readMFA(owner)).toEqual({
        enabled: false,
        recoveryEmail: "",
      });
    });
  });

  test("signs in with a code from the authenticator", async ({ page }) => {
    const user = await createMFAUser();
    await page.goto("/login");
    const login = page.waitForResponse((r) => r.url().endsWith("/api/login"));
    await fillLoginForm(page, user.username, password);

    await expect(page).toHaveURL(/\/mfa-login$/);
    await expect(
      page.getByRole("heading", { name: "Two-Factor Authentication" }),
    ).toBeVisible();
    const response = await login;
    expect(response.status()).toBe(401);
    expect(response.headers()["x-mfa-token"]).toMatch(
      /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/,
    );

    const verified = page.waitForResponse((r) =>
      r.url().endsWith("/api/user/mfa/auth"),
    );
    await fillDigits(page, totp(user.secret));
    await page.getByRole("button", { name: "Verify" }).click();

    await expect(page).toHaveURL(/\/dashboard$/);
    expect((await verified).status()).toBe(200);
  });

  test.describe("recovery codes", () => {
    test("a recovery code completes the password step and is consumed", async ({
      page,
    }) => {
      const user = await createMFAUser();
      const [code, remaining] = user.recoveryCodes;

      await recoverWithCode(page, user.username, code);
      const dialog = page.getByRole("dialog", {
        name: "Recovery window active",
      });
      await expect(dialog).toBeVisible();
      await dialog.getByRole("button", { name: "Close" }).click();

      await expect(page).toHaveURL(/\/dashboard$/);
      expect(await readMFA(user)).toMatchObject({ enabled: true });
      expect(await recoverThroughApi(user.username, code)).toBe(403);
      expect(await recoverThroughApi(user.username, remaining)).toBe(200);
    });

    test("a used recovery code is rejected", async ({ page }) => {
      const user = await createMFAUser();
      const [code, remaining] = user.recoveryCodes;
      expect(await recoverThroughApi(user.username, code)).toBe(200);

      await recoverWithCode(page, user.username, code);

      await expect(page.getByText("Invalid recovery code")).toBeVisible();
      await expect(page).toHaveURL(/\/mfa-recover$/);
      expect(await readMFA(user)).toMatchObject({ enabled: true });
      expect(await recoverThroughApi(user.username, remaining)).toBe(200);
    });

    test("MFA can be turned off inside the recovery window", async ({
      page,
    }) => {
      const user = await createMFAUser();
      const [code] = user.recoveryCodes;

      await recoverWithCode(page, user.username, code);
      await page
        .getByRole("dialog", { name: "Recovery window active" })
        .getByRole("button", { name: "Disable MFA" })
        .click();

      await expect(page).toHaveURL(/\/dashboard$/);
      expect(await readMFA(user)).toMatchObject({ enabled: false });
    });
  });

  test.describe("disabling from the profile", () => {
    test("with a code from the authenticator", async ({ page }) => {
      const user = await createMFAUser();
      await openDisableMFA(page, user);

      await fillDigits(page, totp(user.secret, 1));
      await page.getByRole("button", { name: "Disable MFA" }).click();

      await expect(
        page.getByRole("button", { name: "Enable MFA" }),
      ).toBeVisible();
      expect(await readMFA(user)).toMatchObject({ enabled: false });
    });

    test("with a recovery code", async ({ page }) => {
      const user = await createMFAUser();
      const [code] = user.recoveryCodes;
      await openDisableMFA(page, user);

      await page
        .getByRole("button", { name: "Use recovery code instead" })
        .click();
      await page.getByLabel("Recovery Code").fill(code);
      await page.getByRole("button", { name: "Disable MFA" }).click();

      await expect(
        page.getByRole("button", { name: "Enable MFA" }),
      ).toBeVisible();
      expect(await readMFA(user)).toMatchObject({ enabled: false });
    });
  });

  test.describe("email reset", () => {
    test.skip(!isCloud, emailDeliveryReason);

    test("disables MFA from the profile with both emailed codes", async ({
      page,
    }) => {
      const user = await createMFAUser();
      await openDisableMFA(page, user);

      await page
        .getByRole("button", { name: "Use recovery code instead" })
        .click();
      await page
        .getByRole("button", {
          name: "Lost recovery codes? Request email reset",
        })
        .click();
      await page
        .getByRole("button", { name: "Send Verification Codes" })
        .click();
      await expect(page.getByText("Emails Sent!")).toBeVisible();
      await fillResetCodes(page, await readResetCodes(user));
      await page.getByRole("button", { name: "Disable MFA" }).click();

      await expect(page).toHaveURL(/\/login$/);
      await expect(
        page.getByText("MFA disabled. Sign in again."),
      ).toBeVisible();
      expect(await readMFAAfterReset(user)).toMatchObject({ enabled: false });
    });

    test("emails a code to each address, and both codes reset MFA", async ({
      page,
    }) => {
      const user = await createMFAUser();
      await reachCodePrompt(page, user.username);
      await page.getByRole("link", { name: "Use a recovery code" }).click();
      await page
        .getByRole("link", { name: "Lost the codes? Reset by email" })
        .click();

      await page
        .getByRole("button", { name: "Send Verification Codes" })
        .click();
      await expect(page).toHaveURL(/\/mfa-reset-verify$/);
      await fillResetCodes(page, await readResetCodes(user));
      await page.getByRole("button", { name: "Verify and Reset MFA" }).click();

      await expect(page).toHaveURL(/\/login$/);
      await expect(
        page.getByText("MFA is off. Sign in with your password."),
      ).toBeVisible();
      expect(await readMFAAfterReset(user)).toMatchObject({ enabled: false });
    });

    test("the emailed link resets MFA and the password signs in", async ({
      page,
    }) => {
      const user = await createMFAUser();
      const { codes, path } = await requestReset(user);

      await page.goto(path);
      await fillResetCodes(page, codes);
      await page.getByRole("button", { name: "Reset MFA" }).click();

      await expect(page).toHaveURL(/\/login$/);
      await fillLoginForm(page, user.username, password);
      await expect(page).toHaveURL(/\/dashboard$/);
      expect(await readMFAAfterReset(user)).toMatchObject({ enabled: false });
    });
  });
});

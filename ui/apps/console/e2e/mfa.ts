import { createHmac } from "node:crypto";
import { type Page, expect } from "@playwright/test";
import {
  confirmEmailChange,
  enableMfa,
  generateMfa,
  updateUser,
} from "@/client";
import { buildRequestContext } from "./api";
import { isCloud } from "./env";
import { signIn } from "./helpers";
import { readLatestEmail } from "./mail";
import { buildRandomEmail, password } from "./seed";

const base32Alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";

/**
 * The six-digit TOTP code for the base32 secret now, or stepOffset 30-second steps away from now.
 */
export function totp(secret: string, stepOffset = 0) {
  const bits = secret
    .split("")
    .map((c) => base32Alphabet.indexOf(c).toString(2).padStart(5, "0"))
    .join("");
  const key = Buffer.from(
    (bits.match(/.{8}/g) ?? []).map((byte) => parseInt(byte, 2)),
  );
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(
    BigInt(Math.floor(Date.now() / 30_000) + stepOffset),
  );
  const hmac = createHmac("sha1", key).update(counter).digest();
  const offset = hmac[hmac.length - 1] & 0xf;
  const code = (hmac.readUInt32BE(offset) & 0x7fffffff) % 1_000_000;
  return code.toString().padStart(6, "0");
}

/**
 * Types code into the group named group, one digit per text box.
 */
export async function fillDigits(
  page: Page,
  code: string,
  group = "Verification Code",
) {
  for (const [i, digit] of code.split("").entries()) {
    await page
      .getByRole("group", { name: group })
      .getByRole("textbox")
      .nth(i)
      .fill(digit);
  }
}

/**
 * Signs username in with the shared password and fails unless the page asks for the MFA code.
 */
export async function reachCodePrompt(page: Page, username: string) {
  await signIn(page, username, password);
  await expect(page).toHaveURL(/\/mfa-login$/);
}

/**
 * Signs username in with the shared password and the current TOTP code for secret. Fails unless the
 * page lands on the dashboard.
 */
export async function signInWithMFA(
  page: Page,
  username: string,
  secret: string,
) {
  await reachCodePrompt(page, username);
  await fillDigits(page, totp(secret));
  await page.getByRole("button", { name: "Verify" }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
}

/**
 * Confirms an email change for address through the API, with the id and token from the latest
 * /confirm-email link sent to it. Fails as readLatestEmail does, throws when the link lacks the id
 * or the token, and rejects when the server refuses. Cloud only.
 */
export async function confirmMailedAddress(address: string) {
  const { params } = (await readLatestEmail(address, "/confirm-email")).link;
  const uid = params.get("id");
  const token = params.get("token");
  if (!uid || !token) {
    throw new Error(`expected an id and a token in the link to ${address}`);
  }
  await confirmEmailChange({
    ...buildRequestContext(),
    path: { uid },
    body: { token },
  });
}

/**
 * Sets the recovery email of the session token's user, confirming it with the shared password. On
 * the cloud it also confirms the address from the email the server sends, and fails as
 * confirmMailedAddress does. Rejects when the server refuses the change.
 */
export async function setRecoveryEmail(token: string, recoveryEmail: string) {
  await updateUser({
    ...buildRequestContext({ token }),
    body: { recovery_email: recoveryEmail, current_password: password },
  });
  if (isCloud) await confirmMailedAddress(recoveryEmail);
}

/**
 * Enables MFA for the session token's user, with recoveryEmail as its recovery email, and returns
 * that address, the recovery codes and the TOTP secret. It enables with the code of the previous
 * step, and once more when the server answers 403 to that code, so a step boundary between the two
 * calls does not fail the test. Fails as setRecoveryEmail does, rejects when the server refuses to
 * generate a secret, and fails unless the server enables MFA.
 */
export async function enableMFA(
  token: string,
  { recoveryEmail = buildRandomEmail("recovery") } = {},
) {
  await setRecoveryEmail(token, recoveryEmail);
  const { data: generated } = await generateMfa({
    ...buildRequestContext({ token }),
    throwOnError: true,
  });
  const enable = async () => {
    const { response } = await enableMfa({
      ...buildRequestContext({ token }),
      throwOnError: false,
      body: { code: totp(generated.secret, -1) },
    });
    return response?.status;
  };

  let status = await enable();
  if (status === 403) status = await enable();
  expect(status, "enabling MFA").toBe(200);
  return {
    recoveryEmail,
    recoveryCodes: generated.recovery_codes,
    secret: generated.secret,
  };
}

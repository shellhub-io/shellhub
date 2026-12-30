import { randomUUID } from "node:crypto";
import { type Locator, type Page, expect } from "@playwright/test";
import {
  confirmAccount as confirmAccountSdk,
  registerUser,
  provisioningKeyCreate,
} from "@/client";
import type { AssignableRole } from "@/pages/team/helpers";
import {
  authSessionKey,
  authSessionVersion,
  signedInSession,
} from "@/stores/authSession";
import { buildRequestContext, loginAs } from "./api";
import { readLatestEmail } from "./mail";
import {
  password,
  buildShortId,
  buildUserIdentity,
  createUser,
  createNamespace,
  addMember,
  type NamespaceOptions,
} from "./seed";

/**
 * The skip reason, on enterprise, for a test of the invitation-link flow: enterprise adds an
 * existing user directly, so it makes no link.
 */
export const directMembershipReason =
  "enterprise adds existing users directly, without an invitation link";

/**
 * The skip reason around the cloud holding an invited sign-up for its emailed confirmation: off the
 * cloud for a test of that confirmation, on the cloud for a test where the sign-up joins at once.
 */
export const inviteConfirmationReason =
  "only the cloud holds an invited sign-up for the emailed confirmation";

/**
 * The skip reason for a test that needs a second namespace, which community does not allow.
 */
export const singleNamespaceReason =
  "community binds the instance to a single namespace";

/**
 * The skip reason for a test that reads an email, which only the cloud sends.
 */
export const emailDeliveryReason = "only the cloud sends email";
/**
 * The skip reason for a test of MFA, which community does not have.
 */
export const mfaReason = "MFA exists only in enterprise and cloud";

/**
 * The skip reason for a test of deleting an account from the console, which only the cloud offers.
 */
export const consoleAccountDeletionReason =
  "only the cloud deletes an account from the console";

/**
 * Returns value as a string, or throws "expected {what}" when it is null, undefined or empty. value
 * itself stays unnarrowed, so use what it returns.
 */
export function required(value: string | null | undefined, what: string) {
  if (!value) throw new Error(`expected ${what}`);
  return value;
}

/**
 * The account confirmation code and link from the latest email to address that holds a
 * /confirm-account link. Fails as readLatestEmail does, and throws when the email shows no code.
 * Cloud only.
 */
export async function readConfirmationCode(address: string) {
  const { body, link } = await readLatestEmail(address, "/confirm-account");
  const shown = body
    .querySelector('[aria-label="Confirmation code"]')
    ?.textContent?.trim();
  return {
    code: required(shown, "a confirmation code in the email"),
    link: link.path,
  };
}

/**
 * Confirms the account of address through the API, with the code from its confirmation email and the
 * shared password. Fails as readConfirmationCode does, and rejects when the server refuses the code
 * or the password. Cloud only.
 */
export async function confirmAccount(address: string) {
  const { code } = await readConfirmationCode(address);
  await confirmAccountSdk({
    ...buildRequestContext(),
    body: { identifier: address, code, password },
  });
}

/**
 * Opens the confirmation link of an email on page, a tab that does not remember the password, and
 * confirms with accountPassword. Fails unless the page asks for the password.
 */
export async function confirmFromEmailLink(
  page: Page,
  link: string,
  accountPassword: string,
) {
  await page.goto(link);
  await page.getByLabel("Password", { exact: true }).fill(accountPassword);
  await page.getByRole("button", { name: "Confirm", exact: true }).click();
}

/**
 * Fills the sign-up form on page with username, email and the shared password, accepts the privacy
 * policy and submits. Fails unless the page then asks the user to confirm the email.
 */
export async function submitSignUpForm(
  page: Page,
  { username, email }: { username: string; email: string },
) {
  await page.getByLabel("Name", { exact: true }).fill("E2E Signup");
  await page.getByLabel("Username", { exact: true }).fill(username);
  await page.getByLabel("Email", { exact: true }).fill(email);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByLabel("Confirm Password", { exact: true }).fill(password);
  const privacy = page.getByRole("checkbox", {
    name: "I agree to the Privacy Policy.",
  });
  await privacy.press("Space");
  await expect(privacy).toBeChecked();
  await page.getByRole("button", { name: "Create Account" }).click();
  await expect(page).toHaveURL(/\/confirm-account\?identifier=/);
  await expect(
    page.getByRole("heading", { name: "Confirm your email" }),
  ).toBeVisible();
}

/**
 * Registers a new user through the API, with a random identity built from prefix and the shared
 * password, and returns its username and email. With confirm true, the default, it also confirms
 * the account from the emailed code, which only the cloud sends, and fails as confirmAccount does.
 * Rejects when the server refuses the registration.
 */
export async function signUpUser(prefix: string, { confirm = true } = {}) {
  const user = buildUserIdentity(prefix);
  await registerUser({
    ...buildRequestContext(),
    body: { ...user, name: user.username, password, email_marketing: false },
  });
  if (confirm) await confirmAccount(user.email);
  return user;
}

/**
 * Creates a manual-mode provisioning key in the namespace of the session token and returns its
 * secret. Rejects when the server refuses or returns no secret.
 */
export async function createManualProvisioningKey(token: string) {
  const { data } = await provisioningKeyCreate({
    ...buildRequestContext({ token }),
    body: { name: `e2e-${buildShortId()}`, mode: "manual" },
  });
  if (!data.key) throw new Error("expected a provisioning key secret");
  return data.key;
}

/**
 * Creates a user and a namespace it owns, signs the user in, and returns the owner with its token,
 * the namespace name, the tenant and a manual provisioning key. admin makes the owner an instance
 * administrator. legacy builds the namespace the way older releases stored it, and then there is no
 * provisioning key. Throws as createUser and createNamespace do, and rejects when the owner's login
 * is refused or the server refuses or returns no provisioning key.
 */
export async function createTeam({
  admin = false,
  legacy = false,
}: { admin?: boolean } & NamespaceOptions = {}) {
  const owner = createUser("owner", { admin });
  const namespace = `e2e-team-${buildShortId()}`;
  const tenant = randomUUID();
  createNamespace(owner.username, namespace, tenant, { legacy });
  const { token } = await loginAs(owner.username, password);
  const provisioningKey = legacy
    ? undefined
    : await createManualProvisioningKey(token);
  return { owner: { ...owner, token }, namespace, tenant, provisioningKey };
}

/**
 * Creates a team as createTeam does, adds a new user to it with role, and returns the team with the
 * member's token and id. Fails as createTeam does, throws as createUser and addMember do, rejects
 * when the member's login is refused, and throws when the member does not land in the team's
 * namespace after it signs in.
 */
export async function createTeamWithMember(
  role: AssignableRole,
  options: NamespaceOptions = {},
) {
  const team = await createTeam(options);
  const member = createUser("member");
  addMember(member.username, team.namespace, role);
  const { token, tenant, id } = await loginAs(member.username, password);
  if (tenant !== team.tenant) {
    throw new Error(`${member.username} did not land in ${team.namespace}`);
  }
  return { ...team, member: { ...member, token, id } };
}

/**
 * Creates two teams and makes the first team's owner an administrator of the second, so a test can
 * switch namespaces as one user. Returns the first team with the second as other. Fails as
 * createTeam and addMember do.
 */
export async function createTeamWithOwnerInAnother(
  options: NamespaceOptions = {},
) {
  const team = await createTeam(options);
  const other = await createTeam(options);
  addMember(team.owner.username, other.namespace, "administrator");
  return { ...team, other };
}

/**
 * Checks the radio named name inside scope by clicking the label that wraps it, the way a user does
 * because the input is visually hidden. Fails unless the radio is checked after the click.
 */
export async function chooseRadio(scope: Page | Locator, name: string) {
  const radio = scope.getByRole("radio", { name });
  // eslint-disable-next-line playwright/no-raw-locators -- the radio is visually hidden, so a user clicks the label that wraps it
  await radio.locator("xpath=ancestor::label[1]").click();
  await expect(radio).toBeChecked();
}

/**
 * The table rows on page that contain text.
 */
export function findRow(page: Page, text: string) {
  return page.getByRole("row").filter({ hasText: text });
}

/**
 * Generates a key through a Generate Key dialog: it fills a random name, submits with the submit
 * button, reads the plaintext shown under keyLabel and closes the dialog. Returns the name and the
 * key. Fails when the plaintext stays empty or the key's row does not show in the list, and throws
 * when the plaintext cannot be read.
 */
export async function generateKey(
  page: Page,
  {
    dialog,
    submit,
    keyLabel,
  }: { dialog: string; submit: string; keyLabel: string },
) {
  const name = `e2e-${buildShortId()}`;
  await page.getByRole("button", { name: "Generate Key" }).click();
  const generate = page.getByRole("dialog", { name: dialog });
  await generate.getByLabel("Name").fill(name);
  await generate.getByRole("button", { name: submit, exact: true }).click();
  const plaintext = generate.getByLabel(keyLabel, { exact: true });
  await expect(plaintext).toHaveText(/\S+/);
  const key = await plaintext.textContent();
  if (!key) throw new Error(`expected the plaintext of ${name}`);
  await generate.getByRole("button", { name: "Done" }).click();
  await expect(findRow(page, name)).toBeVisible();
  return { name, key };
}

/**
 * Fills the sign-in form on page and submits it. It waits for nothing after the click, so the
 * caller asserts where the page lands.
 */
export async function fillLoginForm(
  page: Page,
  username: string,
  password: string,
) {
  await page.getByLabel("Username", { exact: true }).fill(username);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Sign In" }).click();
}

/**
 * Opens the sign-in page and submits username and password, like fillLoginForm.
 */
export async function signIn(page: Page, username: string, password: string) {
  await page.goto("/login");
  await fillLoginForm(page, username, password);
}

/**
 * Signs username in through the API with the shared password and opens path already signed in, so a
 * test skips the sign-in form. The session goes into localStorage once per page, so a reload or a
 * sign-out keeps what the app did with it. Rejects when the server refuses the login.
 */
export async function signInAndOpen(
  page: Page,
  username: string,
  path: string,
) {
  const session = await loginAs(username, password);
  await page.addInitScript(
    ({ key, value, seeded }) => {
      if (window !== window.top || sessionStorage.getItem(seeded)) return;
      sessionStorage.setItem(seeded, "1");
      localStorage.setItem(key, value);
    },
    {
      key: authSessionKey,
      seeded: `e2e-session-${randomUUID()}`,
      value: JSON.stringify({
        state: signedInSession(session),
        version: authSessionVersion,
      }),
    },
  );
  await page.goto(path);
}

/**
 * The token of the session the browser of page has stored, or null when it stores no session or one
 * without a token.
 */
export async function storedToken(page: Page): Promise<string | null> {
  const stored = await page.evaluate(
    (key) => localStorage.getItem(key),
    authSessionKey,
  );
  const session = JSON.parse(stored ?? "null") as {
    state: { token: string | null };
  } | null;
  return session?.state.token ?? null;
}

/**
 * Signs out through the account menu of username. Fails unless the page lands on /login and the
 * browser drops the token.
 */
export async function signOut(page: Page, username: string) {
  await page
    .getByRole("button", { name: `Account menu for ${username}` })
    .click();
  await page.getByRole("button", { name: "Logout" }).click();
  await expect(page).toHaveURL(/\/login$/);
  await expect.poll(() => storedToken(page)).toBeNull();
}

/**
 * The selected tab in the console's open-views strip, which names the current namespace. Scoped
 * to that strip because pages such as team render tablists of their own.
 */
export function activeViewTab(page: Page) {
  return page
    .getByRole("tablist", { name: "Open views" })
    .getByRole("tab", { selected: true });
}

/**
 * Holds every request the page makes to url until release is called. requested waits until one
 * reaches the hold, and release lets them through and waits until one was served. Both fail the
 * test naming url when no request gets there, so a matcher that stops matching breaks the test
 * instead of skipping what it holds back.
 */
export async function holdRoute(
  page: Page,
  url: string | RegExp | ((url: URL) => boolean),
) {
  let open = () => {};
  const opened = new Promise<void>((resolve) => (open = resolve));
  let reached = false;
  let served = false;
  await page.route(url, async (route) => {
    reached = true;
    await opened;
    await route.continue();
    served = true;
  });
  const matcher =
    typeof url === "function" ? url.name || url.toString() : url.toString();
  const waitFor = (done: () => boolean, what: string) =>
    expect
      .poll(done, { message: `no request to ${matcher} was ${what}` })
      .toBe(true);
  return {
    requested: () => waitFor(() => reached, "held"),
    release: async () => {
      open();
      await waitFor(() => served, "served");
    },
  };
}

/**
 * Opens namespace in a new tab through the New tab picker. Fails unless the selected view tab then
 * names that namespace.
 */
export async function switchNamespace(page: Page, namespace: string) {
  await page.getByRole("button", { name: "New tab" }).click();
  const picker = page.getByRole("dialog", { name: "New tab" });
  await picker.getByRole("combobox").fill(namespace);
  await picker.getByRole("option", { name: namespace }).click();
  await expect(activeViewTab(page)).toHaveText(new RegExp(`${namespace}$`));
}

/**
 * Opens the invitation link and signs up as username with the shared password. Fails unless the
 * invitation page shows within 10 seconds, then submits the form, and the caller asserts where the
 * page lands.
 */
export async function signUpFromInvite(
  page: Page,
  link: string,
  username: string,
) {
  await page.goto(link);
  await expect(page.getByRole("heading", { name: /invited/i })).toBeVisible({
    timeout: 10000,
  });
  await page.getByLabel("Name", { exact: true }).fill("E2E Signup");
  await page.getByLabel("Username", { exact: true }).fill(username);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByLabel("Confirm password").fill(password);
  await page.getByRole("button", { name: "Join Namespace" }).click();
}

/**
 * Signs username in and deletes its account from the danger zone with the shared password. Rejects
 * when the login is refused, and fails unless the page lands on /login. Only the cloud offers this.
 */
export async function deleteOwnAccount(page: Page, username: string) {
  await signInAndOpen(page, username, "/account/danger-zone");
  await page.getByRole("button", { name: "Delete account" }).click();
  const dialog = page.getByRole("dialog", { name: "Delete account" });
  await dialog.getByLabel("Password", { exact: true }).fill(password);
  await dialog.getByRole("button", { name: "Delete account" }).click();
  await expect(page).toHaveURL(/\/login$/);
}

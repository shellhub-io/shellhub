import {
  type Browser,
  type Locator,
  type Page,
  expect,
} from "@playwright/test";
import {
  acceptInvite,
  acceptDevicePairing,
  apiKeyList,
  authDevice,
  createDevicePairing,
  getDevices,
  listAccessPolicies,
  listNamespaceMembers,
} from "@/client";
import type { AssignableRole } from "@/pages/team/helpers";
import {
  type Endpoint,
  buildRequestContext,
  createApiKey,
  expectStatus,
  expectLoginStatus,
  invite,
  loginAs,
} from "./api";
import { buildDeviceAuthRequest, signDeviceAuth } from "./devices";
import { isCloud, isCommunity, isEnterprise } from "./env";
import {
  activeViewTab,
  chooseRadio,
  createTeam,
  consoleAccountDeletionReason,
  createTeamWithMember,
  deleteOwnAccount,
  findRow,
  signIn,
  signInAndOpen,
  directMembershipReason,
  inviteConfirmationReason,
  confirmFromEmailLink,
  readConfirmationCode,
  signUpFromInvite,
  singleNamespaceReason,
  switchNamespace,
} from "./helpers";
import {
  password,
  buildShortId,
  buildRandomEmail,
  addMember,
  createUser,
} from "./seed";
import { test } from "./test";

function inviteCode(link: string) {
  const code = new URL(link).searchParams.get("invite");
  if (!code) throw new Error(`expected an invite code in ${link}`);
  return code;
}

async function createTeamWithMemberKey() {
  const team = await createTeamWithMember("administrator");
  const { name, key } = await createApiKey(team.member.token);
  return {
    ...team,
    member: { ...team.member, apiKey: key, apiKeyName: name },
  };
}

async function expectKeyKept(
  endpoint: Endpoint,
  owner: { token: string },
  member: { apiKey: string; apiKeyName: string },
) {
  await expectStatus(endpoint, { apiKey: member.apiKey }, 200);
  const { data } = await apiKeyList(
    buildRequestContext({ token: owner.token }),
  );
  expect(data?.map((key) => key.name)).toContain(member.apiKeyName);
}

type MemberWithKey = { token: string; apiKey: string };

async function expectMemberStatus(
  endpoint: Endpoint,
  { token, apiKey }: MemberWithKey,
  status: number,
) {
  await expectStatus(endpoint, { token }, status);
  await expectStatus(endpoint, { apiKey }, status);
}

const listMembers =
  (tenant: string): Endpoint =>
  (opts) =>
    listNamespaceMembers({ ...opts, path: { tenant } });

async function expectInvitationPage(
  browser: Browser,
  link: string,
  heading: string,
) {
  const page = await browser.newPage();
  await page.goto(link);
  await expect(page.getByRole("heading", { name: heading })).toBeVisible();
  await page.close();
}

async function confirmDialog(page: Page, dialog: string, button: string) {
  await page
    .getByRole("dialog", { name: dialog })
    .getByRole("button", { name: button })
    .click();
}

const pendingApprovalReason =
  "only enterprise holds the invitee of a non-admin for an instance admin's approval";

test.describe("invitations", () => {
  test("signing up through an invitation consumes the user invitation", async ({
    page,
    browser,
  }) => {
    test.skip(isEnterprise, pendingApprovalReason);
    test.skip(isCloud, inviteConfirmationReason);
    const { owner, tenant } = await createTeam();
    const email = buildRandomEmail("invitee");
    const username = `e2e-invitee-${buildShortId()}`;
    const { link } = await invite(owner.token, tenant, email);

    await signUpFromInvite(page, link, username);

    await expect(page.getByRole("heading", { name: "You're in" })).toBeVisible({
      timeout: 15000,
    });
    await expectInvitationPage(browser, link, "Invitation Unavailable");
    const { tenant: joined } = await loginAs(username, password);
    expect(joined).toBe(tenant);
  });

  test("signing up through an invitation joins once the emailed confirmation is followed", async ({
    page,
    browser,
  }) => {
    test.skip(!isCloud, inviteConfirmationReason);
    const { owner, tenant } = await createTeam();
    const email = buildRandomEmail("invitee");
    const username = `e2e-invitee-${buildShortId()}`;
    const { link } = await invite(owner.token, tenant, email);

    await signUpFromInvite(page, link, username);

    await expect(page).toHaveURL(/\/confirm-account/, { timeout: 15000 });
    const confirmation = await readConfirmationCode(email);
    await confirmFromEmailLink(page, confirmation.link, password);
    await expect(page).toHaveURL(/\/dashboard$/);
    await expectInvitationPage(browser, link, "Invitation Unavailable");
    const { tenant: joined } = await loginAs(username, password);
    expect(joined).toBe(tenant);
  });

  test("a non-admin's invitee signs in only after an instance admin approves", async ({
    page,
    browser,
  }) => {
    test.skip(!isEnterprise, pendingApprovalReason);
    const { owner, tenant } = await createTeam();
    const email = buildRandomEmail("invitee");
    const username = `e2e-invitee-${buildShortId()}`;
    const { link } = await invite(owner.token, tenant, email);

    await signUpFromInvite(page, link, username);
    await expect(
      page.getByRole("heading", { name: "Waiting for Approval" }),
    ).toBeVisible({ timeout: 15000 });
    await expectInvitationPage(browser, link, "Invitation Unavailable");
    await signIn(page, username, password);
    await expect(
      page.getByText("Your account is waiting for an administrator"),
    ).toBeVisible();

    const { owner: admin } = await createTeam({ admin: true });
    await signInAndOpen(page, admin.username, "/admin/users");
    await page
      .getByLabel("Search users by name, username or email")
      .fill(username);
    const row = findRow(page, email);
    await expect(row).toContainText("Awaiting Approval");
    await row
      .getByRole("button", { name: `Approve account for ${email}` })
      .click();
    await confirmDialog(page, "Approve user", "Approve");
    await expect(row).toContainText("Confirmed");

    const { tenant: joined } = await loginAs(username, password);
    expect(joined).toBe(tenant);
  });

  test("a used invitation link stops working", async ({ browser }) => {
    test.skip(isEnterprise, directMembershipReason);
    const { owner, tenant } = await createTeam();
    const invitee = createUser("invitee");
    const { link } = await invite(owner.token, tenant, invitee.email);

    const { token } = await loginAs(invitee.username, password);
    await acceptInvite({
      ...buildRequestContext({ token }),
      path: { tenant },
      body: { code: inviteCode(link) },
    });

    await expectInvitationPage(browser, link, "Invitation Unavailable");
  });

  test("cancelling an invitation kills its link", async ({ page, browser }) => {
    const { owner, tenant } = await createTeam();
    const email = buildRandomEmail("invitee");
    const { link } = await invite(owner.token, tenant, email);
    await expectInvitationPage(browser, link, "You've been invited");

    await signInAndOpen(page, owner.username, "/team");
    const row = findRow(page, email);
    await row.getByRole("button", { name: "Cancel invitation" }).click();
    await confirmDialog(page, "Cancel Invitation", "Cancel Invitation");
    await expect(row).toHaveCount(0);

    await expectInvitationPage(browser, link, "Invitation Unavailable");
  });
});

async function keepAsTeamDevices(dialog: Locator, names: string[]) {
  for (const name of names) {
    const keep = dialog.getByRole("checkbox", {
      name: `Keep ${name} as a team device`,
    });
    await keep.press("Space");
    await expect(keep).toBeChecked();
  }
}

async function changeRole(
  page: Page,
  owner: { username: string },
  member: { email: string },
  role: AssignableRole,
  keep: string[] = [],
) {
  await signInAndOpen(page, owner.username, "/team");
  const row = findRow(page, member.email);
  await row.getByRole("button", { name: "Edit role" }).click();
  const drawer = page.getByRole("dialog", { name: "Edit Role" });
  await chooseRadio(drawer, role);
  await keepAsTeamDevices(drawer, keep);
  await drawer.getByRole("button", { name: "Save role" }).click();
  await expect(row).toContainText(role);
}

async function removeMember(
  page: Page,
  owner: { username: string },
  member: { email: string },
  keep: string[] = [],
) {
  await signInAndOpen(page, owner.username, "/team");
  const row = findRow(page, member.email);
  await row.getByRole("button", { name: "Remove member" }).click();
  await keepAsTeamDevices(
    page.getByRole("dialog", { name: "Remove Member" }),
    keep,
  );
  await confirmDialog(page, "Remove Member", "Remove");
  await expect(row).toHaveCount(0);
}

async function leaveNamespace(page: Page, member: { username: string }) {
  await signInAndOpen(page, member.username, "/settings");
  await page.getByRole("button", { name: "Leave", exact: true }).click();
  await confirmDialog(page, "Leave Namespace", "Leave");
  await expect(page).toHaveURL(/\/login$/);
}

test.describe("roles", () => {
  for (const role of [
    "operator",
    "observer",
  ] as const satisfies readonly AssignableRole[]) {
    test(`demoting an administrator to ${role} restricts their token but not their API keys`, async ({
      page,
    }) => {
      const { owner, member } = await createTeamWithMemberKey();
      await expectMemberStatus(listAccessPolicies, member, 200);

      await changeRole(page, owner, member, role);

      await expectStatus(listAccessPolicies, { token: member.token }, 403);
      await expectKeyKept(listAccessPolicies, owner, member);
    });
  }
});

test.describe("losing membership", () => {
  test("removing a member ends their token but not the API keys they created", async ({
    page,
  }) => {
    const { owner, member, tenant } = await createTeamWithMemberKey();
    await expectMemberStatus(listMembers(tenant), member, 200);

    await removeMember(page, owner, member);

    await expectStatus(listMembers(tenant), { token: member.token }, 401);
    await expectKeyKept(listMembers(tenant), owner, member);
  });

  test("leaving ends the session and the membership but not the API keys they created", async ({
    page,
  }) => {
    const { owner, member, tenant } = await createTeamWithMemberKey();
    await expectMemberStatus(listMembers(tenant), member, 200);

    await leaveNamespace(page, member);

    await expectStatus(listMembers(tenant), { token: member.token }, 401);
    await expectKeyKept(listMembers(tenant), owner, member);

    const { data: members } = await listNamespaceMembers({
      ...buildRequestContext({ token: owner.token }),
      path: { tenant },
    });
    expect(members.map((m) => m.username)).toEqual([owner.username]);
  });
});

test.describe("namespace switching", () => {
  test.skip(isCommunity, singleNamespaceReason);

  test("a member of two teams switches between them", async ({ page }) => {
    const { namespace, member } = await createTeamWithMember("observer");
    const otherTeam = await createTeam();
    addMember(member.username, otherTeam.namespace, "observer");

    await signInAndOpen(page, member.username, "/dashboard");
    const activeTab = activeViewTab(page);
    await expect(activeTab).toHaveText(new RegExp(`${namespace}$`));

    await switchNamespace(page, otherTeam.namespace);
  });
});

async function requestPairing() {
  const body = buildDeviceAuthRequest();
  const { data } = await createDevicePairing({
    ...buildRequestContext(),
    body,
  });
  if (!data.code) {
    throw new Error(`expected a pairing code for ${body.hostname}`);
  }
  return { code: data.code, name: body.hostname, body };
}

type PairedDevice = ReturnType<typeof buildDeviceAuthRequest> & {
  tenant_id: string;
};

async function pairDevice(
  member: { token: string },
  tenant: string,
): Promise<PairedDevice> {
  const { code, name, body } = await requestPairing();
  const { data } = await acceptDevicePairing({
    ...buildRequestContext({ token: member.token }),
    path: { code },
    body: { tenant_id: tenant },
  });
  if (!data.uid) throw new Error(`expected ${name} to join ${tenant}`);
  return { ...body, tenant_id: tenant };
}

async function authenticateAgent(device: PairedDevice) {
  const { response } = await authDevice({
    ...buildRequestContext(),
    throwOnError: false,
    body: await signDeviceAuth(device),
  });
  return response?.status;
}

async function readAcceptedDevices(owner: { token: string }) {
  const { data } = await getDevices({
    ...buildRequestContext({ token: owner.token }),
    query: { status: "accepted" },
  });
  return data.map(({ name, owner_id }) => ({ name, owner_id }));
}

test.describe("paired devices", () => {
  test("accepting a pairing makes the accepting member the owner", async ({
    page,
  }) => {
    const { owner, member, namespace } = await createTeamWithMember("operator");
    const { code, name } = await requestPairing();

    await signInAndOpen(page, member.username, `/accept-device?code=${code}`);
    await expect(
      page.getByRole("region", { name: "Accepting as" }),
    ).toContainText(member.email);
    await page.getByRole("button", { name: "Accept device" }).click();
    await expect(
      page.getByRole("heading", { name: "Device accepted" }),
    ).toBeVisible();
    await expect(page.getByText(`It's in ${namespace} now`)).toBeVisible();
    await page.getByRole("button", { name: "View device" }).click();

    await expect(page.getByRole("heading", { name })).toBeVisible();
    await expect(page.getByLabel("Paired by", { exact: true })).toContainText(
      member.email,
    );
    expect(await readAcceptedDevices(owner)).toStrictEqual([
      { name, owner_id: member.id },
    ]);
  });

  test("demoting to observer keeps the ticked device for the team and removes the rest", async ({
    page,
  }) => {
    const { owner, member, tenant } = await createTeamWithMember("operator");
    const kept = await pairDevice(member, tenant);
    const removed = await pairDevice(member, tenant);

    await changeRole(page, owner, member, "observer", [kept.hostname]);

    expect(await readAcceptedDevices(owner)).toStrictEqual([
      { name: kept.hostname, owner_id: undefined },
    ]);
    expect(await authenticateAgent(kept)).toBe(200);
    expect(await authenticateAgent(removed)).toBe(401);
  });

  test("removing a member keeps the ticked device for the team and removes the rest", async ({
    page,
  }) => {
    const { owner, member, tenant } = await createTeamWithMember("operator");
    const kept = await pairDevice(member, tenant);
    const removed = await pairDevice(member, tenant);

    await removeMember(page, owner, member, [kept.hostname]);

    expect(await readAcceptedDevices(owner)).toStrictEqual([
      { name: kept.hostname, owner_id: undefined },
    ]);
    expect(await authenticateAgent(kept)).toBe(200);
    expect(await authenticateAgent(removed)).toBe(401);
  });

  test("leaving removes the member's paired devices", async ({ page }) => {
    const { owner, member, tenant } = await createTeamWithMember("operator");
    const removed = await pairDevice(member, tenant);

    await leaveNamespace(page, member);

    expect(await readAcceptedDevices(owner)).toStrictEqual([]);
    expect(await authenticateAgent(removed)).toBe(401);
  });

  test("deleting the account removes the member's paired devices", async ({
    page,
  }) => {
    test.skip(!isCloud, consoleAccountDeletionReason);
    const { owner, member, tenant } = await createTeamWithMember("operator");
    const removed = await pairDevice(member, tenant);

    await deleteOwnAccount(page, member.username);

    await expectLoginStatus(member.username, password, 401);

    expect(await readAcceptedDevices(owner)).toStrictEqual([]);
    expect(await authenticateAgent(removed)).toBe(401);
  });
});

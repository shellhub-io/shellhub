import { createPublicKey, verify } from "node:crypto";
import { type Locator, type Page, expect } from "@playwright/test";
import {
  adminUpdateUser,
  createNamespace,
  getAuthenticationSettings,
  getInfo,
  getSamlAuthUrl,
  getUser,
  getUserInfo,
  listInstanceApiKeys,
} from "@/client";
import { buildRequestContext, loginAs } from "./api";
import { instanceWide, isEnterprise, requireEnv } from "./env";
import {
  createTeam,
  fillLoginForm,
  generateKey,
  required,
  signInAndOpen,
  signOut,
} from "./helpers";
import {
  adminContext,
  answerSignOn,
  autoSubmitSignOnResponse,
  buildSamlUser,
  buildSignOnResponse,
  collectSignIn,
  disableSaml,
  enableSaml,
  identityProvider,
  idpCertificate,
  postSignOnResponse,
  samlReason,
  signInThroughApi,
  signInWithSso,
  signOnURLs,
  waitForSessionToken,
} from "./saml";
import { buildShortId, composeExec, password } from "./seed";
import { test } from "./test";

test.skip(!isEnterprise, samlReason);
test.afterEach(disableSaml);

async function readSamlSettings() {
  const { data } = await getAuthenticationSettings(await adminContext());
  if (!data.saml) throw new Error("expected the SAML settings");
  return data.saml;
}

async function readSessionUser(token: string) {
  const { data } = await getUserInfo(buildRequestContext({ token }));
  return data;
}

const endpointOf = (url: URL) => `${url.origin}${url.pathname}`;

async function readSignOnTarget() {
  // eslint-disable-next-line typescript/no-deprecated -- SAML stays supported for the configurations that already use it
  const { data } = await getSamlAuthUrl(buildRequestContext());
  return endpointOf(new URL(data.url));
}

async function readOfferedSaml() {
  const { data } = await getInfo(buildRequestContext());
  return data.authentication?.saml;
}

const stripCertificate = (pem: string) =>
  pem.replace(/-----(BEGIN|END) CERTIFICATE-----|\s/g, "");

function expectIdpCertificate(certificates: string[] | undefined) {
  expect(certificates?.map(stripCertificate)).toEqual([
    stripCertificate(idpCertificate),
  ]);
}

const bindingNames = {
  post: "urn:oasis:names:tc:SAML:2.0:bindings:HTTP-POST",
  redirect: "urn:oasis:names:tc:SAML:2.0:bindings:HTTP-Redirect",
};

type Binding = keyof typeof bindingNames;

function buildIdpMetadata(
  entityId: string,
  bindings: Binding[] = ["post", "redirect"],
) {
  return [
    `<md:EntityDescriptor xmlns:md="urn:oasis:names:tc:SAML:2.0:metadata" xmlns:ds="http://www.w3.org/2000/09/xmldsig#" entityID="${entityId}">`,
    '<md:IDPSSODescriptor protocolSupportEnumeration="urn:oasis:names:tc:SAML:2.0:protocol">',
    '<md:KeyDescriptor use="signing"><ds:KeyInfo><ds:X509Data>',
    `<ds:X509Certificate>${stripCertificate(idpCertificate)}</ds:X509Certificate>`,
    "</ds:X509Data></ds:KeyInfo></md:KeyDescriptor>",
    ...bindings.map(
      (binding) =>
        `<md:SingleSignOnService Binding="${bindingNames[binding]}" Location="${signOnURLs[binding]}"/>`,
    ),
    "</md:IDPSSODescriptor>",
    "</md:EntityDescriptor>",
  ].join("");
}

async function publishIdpMetadata(entityId: string, bindings?: Binding[]) {
  const file = `e2e-idp-${buildShortId()}.xml`;
  const metadata = buildIdpMetadata(entityId, bindings);
  composeExec("ui", ["sh", "-c", `cat > /var/www/${file}`], metadata);
  const served = await fetch(new URL(file, requireEnv("E2E_BASE_URL")));
  if ((await served.text()) !== metadata) {
    throw new Error(`expected the ui service to serve ${file}`);
  }
  return `http://ui:8080/${file}`;
}

const rsaSha256 = "http://www.w3.org/2001/04/xmldsig-more#rsa-sha256";

function isSignedBy(url: URL, certificate: string) {
  const encoded = new Map(
    url.search
      .slice(1)
      .split("&")
      .map((pair) => {
        const at = pair.indexOf("=");
        return [pair.slice(0, at), pair.slice(at + 1)] as const;
      }),
  );
  const signature = required(encoded.get("Signature"), `a Signature in ${url}`);
  const algorithm = decodeURIComponent(
    required(encoded.get("SigAlg"), `a SigAlg in ${url}`),
  );
  if (algorithm !== rsaSha256) {
    throw new Error(
      `expected the request signed with RSA-SHA256, got ${algorithm}`,
    );
  }
  const signed = ["SAMLRequest", "RelayState", "SigAlg"]
    .filter((name) => encoded.has(name))
    .map((name) => `${name}=${encoded.get(name)}`)
    .join("&");
  return verify(
    "sha256",
    Buffer.from(signed),
    createPublicKey(certificate),
    Buffer.from(decodeURIComponent(signature), "base64"),
  );
}

const buildEntityId = () => `${identityProvider}/${buildShortId()}`;

async function openAuthenticationSettings(page: Page) {
  const { owner: admin } = await createTeam({ admin: true });
  await signInAndOpen(page, admin.username, "/admin/settings/authentication");
  return admin;
}

const samlRowEdit = (page: Page) =>
  page.getByRole("button", { name: "Edit SAML" });

const samlDialog = (page: Page) =>
  page.getByRole("dialog", { name: "Configure single sign-on" });

async function openSamlDialog(page: Page) {
  await page.getByRole("button", { name: "Add provider" }).click();
  await page.getByRole("menuitem", { name: /^SAML/ }).click();
  return samlDialog(page);
}

async function fillManualFields(dialog: Locator, entityId = identityProvider) {
  await dialog.getByLabel("SSO Redirect URL").fill(signOnURLs.redirect);
  await dialog.getByLabel("Entity ID").fill(entityId);
  await dialog.getByLabel("X.509 Certificate").fill(idpCertificate);
}

async function checkBox(dialog: Locator, name: string) {
  const box = dialog.getByRole("checkbox", { name });
  await box.press("Space");
  await expect(box).toBeChecked();
}

async function saveSamlDialog(dialog: Locator) {
  await dialog.getByRole("button", { name: "Save Configuration" }).click();
  await expect(dialog).toBeHidden();
}

async function saveMetadataUrl(page: Page, metadataUrl: string) {
  const dialog = await openSamlDialog(page);
  await checkBox(dialog, "Use Metadata URL");
  await dialog.getByLabel("IdP Metadata URL").fill(metadataUrl);
  await saveSamlDialog(dialog);
}

async function openEditDialog(page: Page) {
  await samlRowEdit(page).click();
  return samlDialog(page);
}

test.describe("SAML", instanceWide, () => {
  test.describe("Admin configuration", () => {
    test("SAML takes the identity provider from its metadata URL", async ({
      page,
    }) => {
      const entityId = buildEntityId();
      const metadataUrl = await publishIdpMetadata(entityId);
      await openAuthenticationSettings(page);

      await saveMetadataUrl(page, metadataUrl);

      await expect(samlRowEdit(page)).toBeVisible();
      const saml = await readSamlSettings();
      expect(saml).toMatchObject({
        enabled: true,
        idp: {
          entity_id: entityId,
          binding: { post: signOnURLs.post, redirect: signOnURLs.redirect },
        },
      });
      expectIdpCertificate(saml.idp?.certificates);
    });

    test("SAML takes the identity provider from fields entered by hand", async ({
      page,
    }) => {
      const entityId = buildEntityId();
      await openAuthenticationSettings(page);

      const dialog = await openSamlDialog(page);
      await fillManualFields(dialog, entityId);
      await saveSamlDialog(dialog);

      await expect(samlRowEdit(page)).toBeVisible();
      const saml = await readSamlSettings();
      expect(saml).toMatchObject({
        enabled: true,
        idp: {
          entity_id: entityId,
          binding: { redirect: signOnURLs.redirect },
        },
      });
      expectIdpCertificate(saml.idp?.certificates);
      expect(await readSignOnTarget()).toBe(signOnURLs.redirect);
    });

    test("custom attribute mappings name the user's email and name", async ({
      page,
    }) => {
      const admin = await openAuthenticationSettings(page);
      const dialog = await openSamlDialog(page);
      await fillManualFields(dialog);
      await dialog.getByRole("button", { name: "Advanced Settings" }).click();
      await dialog.getByLabel("Email Attribute Mapping").fill("mail");
      await dialog.getByLabel("Name Attribute Mapping").fill("cn");
      await saveSamlDialog(dialog);
      expect((await readSamlSettings()).idp?.mappings).toEqual({
        email: "mail",
        name: "cn",
      });
      await signOut(page, admin.username);

      const user = buildSamlUser();
      await answerSignOn(page.context(), user, {
        attributes: { email: "mail", name: "cn" },
      });
      const token = await signInWithSso(page);

      expect(await readSessionUser(token)).toMatchObject({
        email: user.email,
        name: user.name,
      });
    });

    test("ShellHub signs its authentication requests when asked to", async ({
      page,
    }) => {
      const admin = await openAuthenticationSettings(page);
      const dialog = await openSamlDialog(page);
      await fillManualFields(dialog);
      await dialog.getByRole("button", { name: "Advanced Settings" }).click();
      await checkBox(dialog, "Sign authorization requests");
      await saveSamlDialog(dialog);
      const { sp } = await readSamlSettings();
      expect(sp?.sign_auth_requests).toBe(true);
      const certificate = required(sp?.certificate, "an SP certificate");
      await signOut(page, admin.username);

      const user = buildSamlUser();
      const requests = await answerSignOn(page.context(), user);
      const token = await signInWithSso(page);

      expect(requests).toHaveLength(1);
      expect(endpointOf(requests[0].url)).toBe(signOnURLs.redirect);
      expect(isSignedBy(requests[0].url, certificate)).toBe(true);
      expect((await readSessionUser(token)).email).toBe(user.email);
    });

    test("turning SAML off withdraws the SSO sign-in", async ({ page }) => {
      await enableSaml();
      await openAuthenticationSettings(page);
      await expect(samlRowEdit(page)).toBeVisible();
      expect(await readOfferedSaml()).toBe(true);

      await page.getByRole("button", { name: "Remove SAML" }).click();
      await page
        .getByRole("dialog", { name: "Remove SAML?" })
        .getByRole("button", { name: "Remove" })
        .click();

      await expect(samlRowEdit(page)).toBeHidden();
      expect((await readSamlSettings()).enabled).toBe(false);
      expect(await readOfferedSaml()).toBe(false);
    });

    test("editing the configuration keeps what was not changed", async ({
      page,
    }) => {
      await enableSaml();
      await openAuthenticationSettings(page);
      const entityId = buildEntityId();

      const dialog = await openEditDialog(page);
      await expect(dialog.getByLabel("Entity ID")).toHaveValue(
        identityProvider,
      );
      await dialog.getByLabel("Entity ID").fill(entityId);
      await dialog.getByLabel("SSO POST URL").fill(signOnURLs.post);
      await saveSamlDialog(dialog);

      await expect(samlRowEdit(page)).toBeVisible();
      const saml = await readSamlSettings();
      expect(saml.idp).toMatchObject({
        entity_id: entityId,
        binding: { post: signOnURLs.post, redirect: signOnURLs.redirect },
      });
      expectIdpCertificate(saml.idp?.certificates);
    });

    test("the test link signs a user in through the identity provider", async ({
      page,
    }) => {
      await enableSaml();
      await openAuthenticationSettings(page);
      const user = buildSamlUser();
      const requests = await answerSignOn(page.context(), user);
      const assertionURL = required(
        (await readSamlSettings()).assertion_url,
        "an assertion URL",
      );

      const token = waitForSessionToken(page.context());
      const dialog = await openEditDialog(page);
      await dialog.getByRole("link", { name: "Test sign-in" }).click();

      expect((await readSessionUser(await token)).email).toBe(user.email);
      expect(requests).toHaveLength(1);
      // eslint-disable-next-line playwright/prefer-web-first-assertions -- document is the parsed SAML request, an XML element and not a locator
      expect(
        requests[0].document.getAttribute("AssertionConsumerServiceURL"),
      ).toBe(assertionURL);
    });
  });

  test.describe("Sign-in", () => {
    test.beforeEach(() => enableSaml());

    test("a returning SAML user signs in to their namespace", async ({
      page,
    }) => {
      const user = buildSamlUser();
      const first = await signInThroughApi(user);
      const namespace = `e2e-saml-${buildShortId()}`;
      await createNamespace({
        ...buildRequestContext({ token: first }),
        body: { name: namespace },
      });
      await answerSignOn(page.context(), user);

      const token = await signInWithSso(page);

      await expect(page).toHaveURL(/\/dashboard$/);
      await expect(
        page
          .getByRole("listitem")
          .filter({ has: page.getByRole("heading", { name: "Namespace" }) })
          .getByText(namespace, { exact: true }),
      ).toBeVisible();
      expect((await readSessionUser(token)).id).toBe(
        (await readSessionUser(first)).id,
      );
    });

    test("a first SAML sign-in creates the account", async ({ page }) => {
      const user = buildSamlUser();
      await answerSignOn(page.context(), user);

      const token = await signInWithSso(page);

      const account = await readSessionUser(token);
      expect(account).toMatchObject({
        email: user.email,
        name: user.name,
        origin: "saml",
        auth_methods: ["saml"],
      });
      const { data } = await getUser({
        ...(await adminContext()),
        path: { id: account.id },
      });
      expect(data).toMatchObject({ email: user.email, username: "" });
    });

    test("a sign-in the identity provider starts on its own restarts as one ShellHub sends", async ({
      page,
    }) => {
      const user = buildSamlUser();
      const requests = await answerSignOn(page.context(), user);
      const { action, samlResponse } = await buildSignOnResponse(user, {
        unsolicited: true,
      });

      const token = waitForSessionToken(page.context());
      await page.setContent(
        autoSubmitSignOnResponse(action, { SAMLResponse: samlResponse }),
      );

      expect((await readSessionUser(await token)).email).toBe(user.email);
      expect(requests).toHaveLength(1);
    });

    test("a replayed SAML response starts a new sign-in instead of signing in", async () => {
      const { action, samlResponse } =
        await buildSignOnResponse(buildSamlUser());
      const landing = async () => {
        const response = await postSignOnResponse(action, samlResponse);
        expect(response.status).toBe(303);
        return new URL(
          required(response.headers.get("location"), "a redirect"),
          action,
        );
      };

      const first = await landing();
      expect(first.pathname).toBe("/login");
      expect(first.searchParams.get("sso")).toBe("complete");
      const replayed = await landing();
      expect(replayed.pathname).toBe("/login");
      expect(replayed.searchParams.get("sso")).toBe("start");
    });

    test("a SAML response posted from another browser signs no one in there", async () => {
      const { action, samlResponse, browserCookie } =
        await buildSignOnResponse(buildSamlUser());
      const response = await postSignOnResponse(action, samlResponse);
      expect(response.status).toBe(303);
      const location = new URL(
        required(response.headers.get("location"), "a redirect"),
        action,
      );
      expect(location.search).toBe("?sso=complete");

      const otherBrowser = await buildSignOnResponse(buildSamlUser());
      expect(
        (await collectSignIn(otherBrowser.browserCookie)).response?.status,
      ).toBe(401);
      expect((await collectSignIn()).response?.status).toBe(401);

      const { data } = await collectSignIn(browserCookie);
      expect(data?.token).toBeTruthy();
      expect((await collectSignIn(browserCookie)).response?.status).toBe(401);
    });

    test("a first SAML sign-in with a local account's email links it only after that account's own sign-in", async ({
      browser,
      page,
    }) => {
      const { owner } = await createTeam();
      const { id } = await loginAs(owner.username, password);
      await answerSignOn(page.context(), {
        email: owner.email,
        name: owner.username,
      });

      await page.goto("/login");
      await page.getByRole("button", { name: "Continue with SAML" }).click();

      await expect(
        page.getByText("Sign in to it with its password to link it"),
      ).toBeVisible();
      await expect(page).toHaveURL(/\/login$/);
      const unlinked = await loginAs(owner.username, password);
      expect(await readSessionUser(unlinked.token)).toMatchObject({
        id,
        auth_methods: ["local"],
      });

      await fillLoginForm(page, owner.username, password);
      await expect(page).toHaveURL(/\/sso-link$/);
      await page.getByRole("button", { name: "Link Account" }).click();
      await expect(
        page.getByRole("heading", { name: "Account linked" }),
      ).toBeVisible();

      const next = await browser.newContext();
      try {
        await answerSignOn(next, { email: owner.email, name: owner.username });
        const token = await signInWithSso(await next.newPage());
        expect(await readSessionUser(token)).toMatchObject({
          id,
          user: owner.username,
          auth_methods: ["local", "saml"],
        });
      } finally {
        await next.close();
      }
      expect((await loginAs(owner.username, password)).id).toBe(id);
    });

    test("a first SAML sign-in cannot be linked to an account it did not match", async ({
      page,
    }) => {
      const { owner: victim } = await createTeam();
      const { owner: other } = await createTeam();
      await answerSignOn(page.context(), {
        email: victim.email,
        name: victim.username,
      });

      await page.goto("/login");
      await page.getByRole("button", { name: "Continue with SAML" }).click();
      await expect(
        page.getByText("Sign in to it with its password to link it"),
      ).toBeVisible();

      await fillLoginForm(page, other.username, password);
      await expect(page).toHaveURL(/\/sso-link$/);
      await page.getByRole("button", { name: "Link Account" }).click();

      await expect(
        page.getByText("There is no single sign-on link waiting"),
      ).toBeVisible();
      for (const account of [victim, other]) {
        const { token } = await loginAs(account.username, password);
        expect((await readSessionUser(token)).auth_methods).toEqual(["local"]);
      }
    });
  });

  test.describe("Instance API keys", () => {
    test.beforeEach(() => enableSaml());

    test("a SAML administrator mints an instance API key credited to them", async ({
      page,
    }) => {
      const user = buildSamlUser();
      const first = await signInThroughApi(user);
      const { id, user: username } = await readSessionUser(first);
      expect(username).toBe("");
      await adminUpdateUser({
        ...(await adminContext()),
        path: { id },
        body: { admin: true },
      });
      await createNamespace({
        ...buildRequestContext({ token: first }),
        body: { name: `e2e-saml-${buildShortId()}` },
      });
      await answerSignOn(page.context(), user);

      const token = await signInWithSso(page);
      await expect(page).toHaveURL(/\/dashboard$/);
      await page.goto("/admin/instance-api-keys");

      const { name } = await generateKey(page, {
        dialog: "Generate instance API key",
        submit: "Generate",
        keyLabel: "Your Instance API Key",
      });

      const { data } = await listInstanceApiKeys(
        buildRequestContext({ token }),
      );
      expect(data?.find((key) => key.name === name)?.created_by).toBe(id);
    });
  });

  test.describe("Bindings", () => {
    async function signInThroughEndpoint(page: Page, endpoint: string) {
      const user = buildSamlUser();
      const requests = await answerSignOn(page.context(), user);

      const token = await signInWithSso(page);

      expect(requests).toHaveLength(1);
      expect(endpointOf(requests[0].url)).toBe(endpoint);
      // eslint-disable-next-line playwright/prefer-web-first-assertions -- document is the parsed SAML request, an XML element and not a locator
      expect(requests[0].document.getAttribute("Destination")).toBe(endpoint);
      expect((await readSessionUser(token)).email).toBe(user.email);
    }

    test("the redirect binding sends the request to the redirect endpoint", async ({
      page,
    }) => {
      await enableSaml({
        binding: {
          post: signOnURLs.post,
          redirect: signOnURLs.redirect,
          preferred: "redirect",
        },
      });

      await signInThroughEndpoint(page, signOnURLs.redirect);
    });

    for (const [name, binding, endpoint] of [
      ["redirect", { redirect: signOnURLs.redirect }, signOnURLs.redirect],
      ["POST", { post: signOnURLs.post }, signOnURLs.post],
    ] as const) {
      test(`the admin's test link signs in under the ${name} binding`, async ({
        page,
      }) => {
        await enableSaml({ binding });
        const settings = await readSamlSettings();
        expect(settings?.auth_url).toBe("/api/user/saml/request");
        const user = buildSamlUser();
        const requests = await answerSignOn(page.context(), user);

        const token = waitForSessionToken(page.context());
        await page.goto(required(settings?.auth_url, "a SAML test link"));

        expect((await readSessionUser(await token)).email).toBe(user.email);
        expect(endpointOf(requests[0].url)).toBe(endpoint);
      });
    }

    test("the POST binding sends the request to the POST endpoint", async ({
      page,
    }) => {
      await enableSaml({
        binding: {
          post: signOnURLs.post,
          redirect: signOnURLs.redirect,
          preferred: "post",
        },
      });

      await signInThroughEndpoint(page, signOnURLs.post);
    });

    test("with both endpoints and no preference, the POST binding is used", async ({
      page,
    }) => {
      await enableSaml({
        binding: { post: signOnURLs.post, redirect: signOnURLs.redirect },
      });

      await signInThroughEndpoint(page, signOnURLs.post);
    });

    test("metadata offering only the POST binding signs in through it", async ({
      page,
    }) => {
      const metadataUrl = await publishIdpMetadata(identityProvider, ["post"]);
      const admin = await openAuthenticationSettings(page);

      await saveMetadataUrl(page, metadataUrl);

      const { idp } = await readSamlSettings();
      expect(idp).toMatchObject({
        entity_id: identityProvider,
        binding: { post: signOnURLs.post, redirect: "" },
      });
      await signOut(page, admin.username);
      await signInThroughEndpoint(page, signOnURLs.post);
    });

    test("editing the configuration keeps the preferred binding", async ({
      page,
    }) => {
      await enableSaml({
        binding: {
          post: signOnURLs.post,
          redirect: signOnURLs.redirect,
          preferred: "redirect",
        },
      });
      await openAuthenticationSettings(page);

      const dialog = await openEditDialog(page);
      const entityId = buildEntityId();
      await dialog.getByLabel("Entity ID").fill(entityId);
      await saveSamlDialog(dialog);
      await expect(samlRowEdit(page)).toBeVisible();

      expect((await readSamlSettings()).idp?.binding?.preferred).toBe(
        "redirect",
      );
      expect(await readSignOnTarget()).toBe(signOnURLs.redirect);
    });
  });
});

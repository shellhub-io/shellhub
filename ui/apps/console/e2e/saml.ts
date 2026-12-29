import { randomUUID } from "node:crypto";
import { inflateRawSync } from "node:zlib";
import type { BrowserContext, Page, Request } from "@playwright/test";
import { DOMParser, type Element } from "@xmldom/xmldom";
import sshpk from "sshpk";
import { SignedXml } from "xml-crypto";
import {
  configureSamlAuthentication,
  getSamlAuthUrl,
  redeemSamlSignIn,
} from "@/client";
import { buildRequestContext, loginAs } from "./api";
import { requireEnv } from "./env";
import { required } from "./helpers";
import { buildRandomEmail } from "./seed";
import { buildPrivateKey } from "./vault";

/**
 * The skip reason for a SAML test, which only enterprise runs.
 */
export const samlReason = "only enterprise signs users in with SAML";

/**
 * The entity ID of the test identity provider. The browser never reaches this host: answerSignOn
 * answers its requests.
 */
export const identityProvider = "http://idp.e2e.test";

/**
 * The sign-on URLs of the test identity provider, one per binding.
 */
export const signOnURLs = {
  post: `${identityProvider}/sso/post`,
  redirect: `${identityProvider}/sso/redirect`,
};

/**
 * The SAML attribute names that carry the user's email and name.
 */
export type AttributeNames = { email: string; name: string };

const defaultAttributes: AttributeNames = {
  email: "emailAddress",
  name: "displayName",
};

/**
 * A user of the test identity provider.
 */
export type SamlUser = { email: string; name: string };

/**
 * A SAML user with a random email and a name built from it.
 */
export function buildSamlUser(): SamlUser {
  const email = buildRandomEmail("saml");
  return { email, name: `E2E ${email}` };
}

/**
 * A sign-on request the server sent to the test identity provider: the URL it reached, the parsed
 * AuthnRequest and the RelayState, empty when there was none.
 */
export type SignOnRequest = {
  url: URL;
  document: Element;
  relayState: string;
};

const buildSamlId = () => `_${randomUUID()}`;

function buildSigningKey() {
  const privateKey = buildPrivateKey();
  const certificate = sshpk.createSelfSignedCertificate(
    sshpk.identityForHost(new URL(identityProvider).hostname),
    sshpk.parsePrivateKey(privateKey),
    {
      validFrom: new Date(Date.now() - 60_000),
      validUntil: new Date(Date.now() + 86_400_000),
    },
  );
  return { privateKey, certificate: certificate.toString("pem") };
}

const signingKey = buildSigningKey();

const adminUser = {
  username: requireEnv("E2E_ADMIN_USER"),
  password: requireEnv("E2E_ADMIN_PASSWORD"),
};

/**
 * The PEM certificate of the test identity provider, made when the module loads. Every assertion
 * this module builds is signed with its key; the response around it is not.
 */
export const idpCertificate = signingKey.certificate;

/**
 * Request options that act as the seeded administrator, signed in through the API. Rejects when the
 * login is refused.
 */
export async function adminContext() {
  const { token } = await loginAs(adminUser.username, adminUser.password);
  return buildRequestContext({ token });
}

/**
 * The binding configuration enableSaml sends: the sign-on URL for each binding and which one the
 * server prefers.
 */
export type SamlOptions = {
  binding?: {
    post?: string;
    redirect?: string;
    preferred?: "post" | "redirect";
  };
};

/**
 * Turns on SAML sign-in with the test identity provider as the seeded administrator, with binding
 * as the sign-on configuration and the redirect binding by default. Rejects when the
 * administrator's login or the change is refused.
 */
export async function enableSaml({
  binding = { redirect: signOnURLs.redirect },
}: SamlOptions = {}) {
  // eslint-disable-next-line typescript/no-deprecated -- the suite covers the SAML setup the console still offers, marked Deprecated
  await configureSamlAuthentication({
    ...(await adminContext()),
    body: {
      enable: true,
      idp: {
        entity_id: identityProvider,
        certificate: idpCertificate,
        binding,
      },
      sp: { sign_requests: false },
    },
  });
}

/**
 * Turns SAML sign-in off as the seeded administrator. Rejects when the administrator's login or the
 * change is refused.
 */
export async function disableSaml() {
  // eslint-disable-next-line typescript/no-deprecated -- SAML stays supported for the configurations that already use it
  await configureSamlAuthentication({
    ...(await adminContext()),
    body: { enable: false, idp: {}, sp: {} },
  });
}

const requireAttribute = (request: Element, name: string) =>
  required(request.getAttribute(name), `${name} in the SAML request`);

type AssertionFields = {
  user: SamlUser;
  attributes: AttributeNames;
  requestId?: string;
  consumer: string;
  audience: string;
  issued: string;
  expires: string;
};

const inResponseTo = (requestId?: string) =>
  requestId ? ` InResponseTo="${requestId}"` : "";

function buildAssertion(fields: AssertionFields) {
  const { user, attributes, requestId, consumer, audience, issued, expires } =
    fields;
  return [
    `<saml:Assertion xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion" ID="${buildSamlId()}" Version="2.0" IssueInstant="${issued}">`,
    `<saml:Issuer>${identityProvider}</saml:Issuer>`,
    "<saml:Subject>",
    `<saml:NameID Format="urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress">${user.email}</saml:NameID>`,
    '<saml:SubjectConfirmation Method="urn:oasis:names:tc:SAML:2.0:cm:bearer">',
    `<saml:SubjectConfirmationData${inResponseTo(requestId)} NotOnOrAfter="${expires}" Recipient="${consumer}"/>`,
    "</saml:SubjectConfirmation>",
    "</saml:Subject>",
    `<saml:Conditions NotBefore="${issued}" NotOnOrAfter="${expires}">`,
    `<saml:AudienceRestriction><saml:Audience>${audience}</saml:Audience></saml:AudienceRestriction>`,
    "</saml:Conditions>",
    `<saml:AuthnStatement AuthnInstant="${issued}" SessionIndex="${buildSamlId()}">`,
    "<saml:AuthnContext><saml:AuthnContextClassRef>urn:oasis:names:tc:SAML:2.0:ac:classes:Password</saml:AuthnContextClassRef></saml:AuthnContext>",
    "</saml:AuthnStatement>",
    "<saml:AttributeStatement>",
    `<saml:Attribute Name="${attributes.email}"><saml:AttributeValue>${user.email}</saml:AttributeValue></saml:Attribute>`,
    `<saml:Attribute Name="${attributes.name}"><saml:AttributeValue>${user.name}</saml:AttributeValue></saml:Attribute>`,
    "</saml:AttributeStatement>",
    "</saml:Assertion>",
  ].join("");
}

function signAssertion(response: string) {
  const signature = new SignedXml({
    privateKey: signingKey.privateKey,
    publicCert: signingKey.certificate,
    signatureAlgorithm: "http://www.w3.org/2001/04/xmldsig-more#rsa-sha256",
    canonicalizationAlgorithm: "http://www.w3.org/2001/10/xml-exc-c14n#",
  });
  signature.addReference({
    xpath: "//*[local-name(.)='Assertion']",
    transforms: [
      "http://www.w3.org/2000/09/xmldsig#enveloped-signature",
      "http://www.w3.org/2001/10/xml-exc-c14n#",
    ],
    digestAlgorithm: "http://www.w3.org/2001/04/xmlenc#sha256",
  });
  signature.computeSignature(response, {
    prefix: "ds",
    location: {
      reference: "//*[local-name(.)='Assertion']/*[local-name(.)='Issuer']",
      action: "after",
    },
  });
  return signature.getSignedXml();
}

function buildResponse(
  request: Element,
  user: SamlUser,
  attributes: AttributeNames,
  unsolicited: boolean,
) {
  const now = new Date();
  const fields = {
    user,
    attributes,
    requestId: unsolicited ? undefined : requireAttribute(request, "ID"),
    consumer: requireAttribute(request, "AssertionConsumerServiceURL"),
    audience: required(
      request.getElementsByTagNameNS(
        "urn:oasis:names:tc:SAML:2.0:assertion",
        "Issuer",
      )[0]?.textContent,
      "an Issuer in the SAML request",
    ),
    issued: now.toISOString(),
    expires: new Date(now.getTime() + 5 * 60_000).toISOString(),
  };
  const response = [
    `<samlp:Response xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol" xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion" ID="${buildSamlId()}" Version="2.0" IssueInstant="${fields.issued}" Destination="${fields.consumer}"${inResponseTo(fields.requestId)}>`,
    `<saml:Issuer>${identityProvider}</saml:Issuer>`,
    '<samlp:Status><samlp:StatusCode Value="urn:oasis:names:tc:SAML:2.0:status:Success"/></samlp:Status>',
    buildAssertion(fields),
    "</samlp:Response>",
  ].join("");
  return { consumer: fields.consumer, xml: signAssertion(response) };
}

function buildSignOnRequest(
  url: URL,
  xml: string,
  relayState: string | null,
): SignOnRequest {
  const document = new DOMParser().parseFromString(
    xml,
    "text/xml",
  ).documentElement;
  if (!document) throw new Error("expected a root element in the SAML request");
  return {
    url,
    document,
    relayState: relayState ?? "",
  };
}

function parseRedirectRequest(url: URL): SignOnRequest {
  const encoded = required(
    url.searchParams.get("SAMLRequest"),
    `a SAMLRequest in ${url}`,
  );
  return buildSignOnRequest(
    url,
    inflateRawSync(Buffer.from(encoded, "base64")).toString(),
    url.searchParams.get("RelayState"),
  );
}

function parsePostRequest(url: URL, body: string): SignOnRequest {
  const form = new URLSearchParams(body);
  const encoded = required(
    form.get("SAMLRequest"),
    `a SAMLRequest in the form posted to ${url}`,
  );
  return buildSignOnRequest(
    url,
    Buffer.from(encoded, "base64").toString(),
    form.get("RelayState"),
  );
}

function readSignOnRequest(request: Request) {
  const url = new URL(request.url());
  const endpoint = `${url.origin}${url.pathname}`;
  if (endpoint === signOnURLs.post && request.method() === "POST") {
    return parsePostRequest(url, request.postData() ?? "");
  }
  if (endpoint === signOnURLs.redirect && request.method() === "GET") {
    return parseRedirectRequest(url);
  }
  return undefined;
}

const consumerURL = (consumer: string) =>
  new URL(new URL(consumer).pathname, requireEnv("E2E_BASE_URL"));

/**
 * The SAML response, with a signed assertion, that answers request for user, and where to post it:
 * the assertion consumer of the request, moved onto the stack's base URL. Throws when the request
 * lacks an assertion consumer URL or an issuer, or an ID unless unsolicited. unsolicited leaves
 * InResponseTo out, as an identity-provider-initiated sign-on does.
 */
export function answerSignOnRequest(
  request: SignOnRequest,
  user: SamlUser,
  attributes = defaultAttributes,
  unsolicited = false,
) {
  const { consumer, xml } = buildResponse(
    request.document,
    user,
    attributes,
    unsolicited,
  );
  return {
    action: consumerURL(consumer),
    samlResponse: Buffer.from(xml).toString("base64"),
  };
}

/**
 * How answerSignOn answers: the attribute names to send, and a function that replaces the
 * RelayState before the response goes back.
 */
export type AnswerOptions = {
  attributes?: AttributeNames;
  replaceRelayState?: (relayState: string) => string;
};

/**
 * Makes the test identity provider answer in context: every sign-on request the browser sends to it
 * gets a page that posts a response with a signed assertion for user back to the server. It also
 * turns the server's 303 from /api/user/saml/request into a page that follows it, so the browser
 * reaches the identity provider. Returns the list that collects each request answered. A request on
 * the wrong binding gets a 405.
 */
export async function answerSignOn(
  context: BrowserContext,
  user: SamlUser,
  { attributes, replaceRelayState }: AnswerOptions = {},
) {
  const requests: SignOnRequest[] = [];
  await context.route("**/api/user/saml/request**", async (route) => {
    const response = await route.fetch({ maxRedirects: 0 });
    const location = response.headers().location;
    if (response.status() !== 303 || !location) {
      await route.fulfill({ response });
      return;
    }
    const { location: _, ...headers } = response.headers();
    await route.fulfill({
      response,
      status: 200,
      headers: { ...headers, "content-type": "text/html" },
      body: `<script>location.replace(${JSON.stringify(location)})</script>`,
    });
  });
  await context.route(`${identityProvider}/sso/**`, async (route) => {
    const request = readSignOnRequest(route.request());
    if (!request) {
      await route.fulfill({
        status: 405,
        body: `${route.request().method()} is not the binding of ${route.request().url()}`,
      });
      return;
    }
    const { action, samlResponse } = answerSignOnRequest(
      request,
      user,
      attributes,
    );
    requests.push(request);
    const relayState =
      replaceRelayState?.(request.relayState) ?? request.relayState;
    await route.fulfill({
      contentType: "text/html",
      body: autoSubmitSignOnResponse(action, {
        SAMLResponse: samlResponse,
        RelayState: relayState,
      }),
    });
  });
  return requests;
}

/**
 * An HTML page that posts fields to action as soon as it loads, the way an identity provider sends
 * its response back.
 */
export function autoSubmitSignOnResponse(
  action: URL | string,
  fields: Record<string, string>,
) {
  const inputs = Object.entries(fields)
    .map(
      ([name, value]) =>
        `<input type="hidden" name="${name}" value="${value}">`,
    )
    .join("");
  return `<form method="post" action="${action}">${inputs}</form><script>document.forms[0].submit()</script>`;
}

/**
 * Starts a sign-in through the API and answers it for user. Returns where to post the response, the
 * response, and the browser cookie the server set, which collectSignIn needs. unsolicited answers
 * without InResponseTo. Rejects when the server refuses the sign-in, and throws when it sets no
 * cookie or its redirect carries no usable SAMLRequest.
 */
export async function buildSignOnResponse(
  user: SamlUser,
  { unsolicited = false } = {},
) {
  // eslint-disable-next-line typescript/no-deprecated -- SAML stays supported for the configurations that already use it
  const { data, response } = await getSamlAuthUrl(buildRequestContext());
  const browserCookie = required(
    response.headers.get("set-cookie")?.split(";")[0],
    "the browser cookie from the sign-in request",
  );
  return {
    ...answerSignOnRequest(
      parseRedirectRequest(new URL(data.url)),
      user,
      defaultAttributes,
      unsolicited,
    ),
    browserCookie,
  };
}

/**
 * Asks the server for the session of a finished SAML sign-in, sending browserCookie when there is
 * one. The call does not throw, so a test can assert a refusal.
 */
export function collectSignIn(browserCookie?: string) {
  // eslint-disable-next-line typescript/no-deprecated -- SAML stays supported for the configurations that already use it
  return redeemSamlSignIn({
    ...buildRequestContext(),
    throwOnError: false,
    headers: browserCookie ? { Cookie: browserCookie } : {},
  });
}

/**
 * Posts samlResponse to the assertion consumer at action and returns the response without following
 * its redirect.
 */
export function postSignOnResponse(action: URL, samlResponse: string) {
  return fetch(action, {
    method: "POST",
    redirect: "manual",
    body: new URLSearchParams({ SAMLResponse: samlResponse }),
  });
}

/**
 * Signs user in through SAML with the API only and returns the session token. Fails as
 * buildSignOnResponse does, and throws when the assertion consumer does not redirect to a finished
 * sign-in or no token comes back.
 */
export async function signInThroughApi(user: SamlUser) {
  const { action, samlResponse, browserCookie } =
    await buildSignOnResponse(user);
  const response = await postSignOnResponse(action, samlResponse);
  const location = required(
    response.headers.get("location"),
    `a redirect from the assertion consumer, got ${response.status}`,
  );
  if (new URL(location, action).searchParams.get("sso") !== "complete") {
    throw new Error(
      `expected a finished sign-in, got a redirect to ${location}`,
    );
  }
  const { data } = await collectSignIn(browserCookie);
  return required(data?.token, `a session token after ${location}`);
}

/**
 * Waits until a page in context lands on /login after the assertion consumer, and returns the token
 * the console redeems there. Throws when the server reports missing assertions or the token is
 * missing, and rejects when no page lands there or the console redeems no token before the
 * context's timeout. Start it before the action that begins the sign-in.
 */
export async function waitForSessionToken(context: BrowserContext) {
  const redeemed = context.waitForEvent(
    "response",
    (response) => new URL(response.url()).pathname === "/api/user/saml/token",
  );
  void redeemed.catch(() => undefined);
  const landing = await context.waitForEvent("request", (request) => {
    const url = new URL(request.url());
    return (
      url.pathname === "/login" &&
      (url.searchParams.get("sso") === "complete" ||
        url.searchParams.has("missing_assertions"))
    );
  });
  const missing = new URL(landing.url()).searchParams.get("missing_assertions");
  if (missing !== null) {
    throw new Error(
      `expected a finished sign-in from the assertion consumer, got missing assertions "${missing}"`,
    );
  }
  const { token } = (await (await redeemed).json()) as { token?: string };
  return required(token, "a session token from the finished sign-in");
}

/**
 * Opens the sign-in page, continues with SAML and returns the session token, as waitForSessionToken
 * reads it, so the returned promise fails as waitForSessionToken does. Needs answerSignOn in the
 * page's context.
 */
export async function signInWithSso(page: Page) {
  await page.goto("/login");
  const token = waitForSessionToken(page.context());
  await page.getByRole("button", { name: "Continue with SAML" }).click();
  return token;
}

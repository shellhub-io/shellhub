const FORMBRICKS_CLIENT_API =
  "https://forms.infra.ossystems.io/api/v1/client/cmfd2n0m9000kty01q2p8tmp9";
const SALES_SURVEY_ID = "cmx6olu9w000q01vjgccucnuc";
const REQUEST_TIMEOUT_MS = 8000;

/**
 * FLEET_SIZES lists the fleet sizes the form's slider stops at, as the text the Formbricks survey
 * stores.
 */
export const FLEET_SIZES = [
  "10",
  "25",
  "50",
  "100",
  "250",
  "500",
  "1,000",
  "2,500",
  "5,000",
  "10,000+",
] as const;

/**
 * USE_CASES lists what the visitor mostly wants ShellHub for, as the labels the Formbricks survey
 * stores. The first four follow the use-cases page.
 */
export const USE_CASES = [
  "Remote access to a device fleet",
  "Services behind a device (databases, APIs, other ports)",
  "Web interfaces at a URL",
  "AI agents working on the fleet",
  "Something else",
] as const;

/**
 * PLATFORMS lists what runs on the visitor's devices, as the labels the Formbricks survey stores.
 * More than one can apply.
 */
export const PLATFORMS = [
  "Linux distribution (Debian, Ubuntu, RHEL…)",
  "Yocto",
  "Buildroot",
  "Docker / containers",
  "Custom embedded Linux",
  "Not sure yet",
] as const;

/**
 * FEATURES lists the parts of ShellHub the visitor wants to hear about, as the labels the
 * Formbricks survey stores. Every one is something the product ships today.
 */
export const FEATURES = [
  "SSH and web terminal",
  "File transfer (SCP / SFTP)",
  "Port forwarding and web endpoints",
  "Access policies and SSH key approval",
  "SSO (SAML) and MFA",
  "Session recording and audit",
  "API, MCP and automation",
  "Provisioning devices at scale",
] as const;

/**
 * HOSTING lists how the visitor wants to run ShellHub, as the labels the Formbricks survey stores:
 * managed by ShellHub on a dedicated server, self-hosted on their own infrastructure, or not
 * decided.
 */
export const HOSTING = [
  "Managed by ShellHub",
  "Self-hosted",
  "Not sure yet",
] as const;

/**
 * Intent is what a visitor asked for: a demo, from a page where they are still looking, or a word
 * with sales, from pricing, the enterprise page, getting started or the recorded demo.
 */
export type Intent = "demo" | "sales";

/**
 * SalesLead is what a visitor tells the team: who they are and their company's website, the fleet
 * and what runs on it, their main use case, the parts of ShellHub they care about, how they want to
 * run it, anything else they want to say, the page that sent them to the form, and what they asked
 * for there.
 */
export interface SalesLead {
  name: string;
  email: string;
  company: string;
  website: string;
  devices: (typeof FLEET_SIZES)[number];
  useCase: (typeof USE_CASES)[number];
  platform: (typeof PLATFORMS)[number][];
  features: (typeof FEATURES)[number][];
  hosting: (typeof HOSTING)[number];
  message: string;
  page: string;
  intent: Intent;
}

/**
 * SALES_EMAIL is the address shown under the form for a visitor who would rather write, and offered
 * again when the form cannot be sent.
 */
export const SALES_EMAIL = "comercial@ossystems.com.br";

/**
 * submitSalesLead sends a lead to the Formbricks sales survey as one finished response, with the
 * consent to be written to recorded as accepted, since the form does not send without it. The use
 * case goes out as use_case, the survey's element id; an empty website, an empty feature list and a
 * message that is empty once trimmed are left out, and a kept message goes out trimmed. A build of
 * a pull request's preview (PUBLIC_SITE_ENV=preview) still sends, marked with env "preview", so the
 * request reaches the team as a test that can be found and removed. site is the origin of the page
 * that sent it, which the reply to the lead builds its links from, so a preview's reply links back
 * to that preview. Rejects when the request fails, answers with an error status or takes longer
 * than a few seconds. Under the dev server nothing is sent: the lead is logged and the call
 * resolves as if it had been, so local runs never land among real leads.
 */
export async function submitSalesLead(lead: SalesLead): Promise<void> {
  const { message, useCase, features, website, ...rest } = lead;
  const data = {
    ...rest,
    use_case: useCase,
    ...(website ? { website } : {}),
    ...(features.length ? { features } : {}),
    ...(message.trim() ? { message: message.trim() } : {}),
    consent: "accepted",
    site: window.location.origin,
    ...(import.meta.env.PUBLIC_SITE_ENV === "preview"
      ? { env: "preview" }
      : {}),
  };

  if (import.meta.env.MODE === "development") {
    console.info("Sales lead not sent from the dev server", data);
    return;
  }

  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
  try {
    const res = await fetch(`${FORMBRICKS_CLIENT_API}/responses`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ surveyId: SALES_SURVEY_ID, finished: true, data }),
      signal: controller.signal,
    });
    if (!res.ok) throw new Error(`sales lead: HTTP ${res.status}`);
  } finally {
    clearTimeout(timer);
  }
}

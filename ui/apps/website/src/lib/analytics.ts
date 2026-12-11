import { demoOrigin, githubUrl, selfHostCommunity, signupUrl } from "@/links";
import {
  accepted,
  acceptedCategories,
  consentParam,
  loadsTagManager,
} from "@/lib/consent";
import type { Intent, SalesLead } from "@/lib/salesLead";
import { SITE } from "@/lib/site";
import { withoutLocale } from "@/lib/locale";

/**
 * AnalyticsEvents maps each event the site sends to Google Tag Manager to its parameters. from is
 * the page label a link to /demo carries (pricing, landing, demo-exit), never a path: GA4 records
 * the path every event happened on as page_location by itself.
 */
export interface AnalyticsEvents {
  generate_lead: {
    intent: Intent;
    from: string;
    fleet_size: string;
    email_sha256?: string;
  };
  demo_form_start: { intent: Intent; from: string };
  contact_click: { intent: Intent; from: string };
  start_cloud_click: Record<string, never>;
  self_host_click: Record<string, never>;
  github_click: Record<string, never>;
  watch_demo_click: { from: string };
  demo_chapter_play: { chapter: string; index: number };
  exit_offer_shown: Record<string, never>;
}

type Tracked = {
  [E in keyof AnalyticsEvents]: { event: E; params: AnalyticsEvents[E] };
}[keyof AnalyticsEvents];

declare global {
  interface Window {
    dataLayer?: unknown[];
  }
}

function isSignUpLink(href: string): boolean {
  return href.split("?")[0] === signupUrl;
}

function consented(): boolean {
  return loadsTagManager(acceptedCategories() ?? []);
}

/**
 * track pushes an event onto the Tag Manager data layer when the visitor accepted analytics or
 * marketing, the purposes Tag Manager loads for, and does nothing otherwise, so a visitor who
 * rejected both or has not answered sends nothing. Each tag in the container decides from Consent
 * Mode whether the event reaches it.
 */
export function track({ event, params }: Tracked): void {
  if (!consented()) return;
  (window.dataLayer ??= []).push({ event, ...params });
}

async function hashEmail(email: string): Promise<string> {
  const bytes = new TextEncoder().encode(email.trim().toLowerCase());
  const digest = await crypto.subtle.digest("SHA-256", bytes);
  return [...new Uint8Array(digest)]
    .map((b) => b.toString(16).padStart(2, "0"))
    .join("");
}

/**
 * reportLead tracks generate_lead for a sent demo request when track would send it, and does
 * nothing otherwise. With marketing accepted the event also carries the hex SHA-256 of the email
 * trimmed and lowercased, never the address itself, for the ad platforms to match; without it the
 * email is not hashed at all. When the browser cannot hash, it logs why and reports the lead
 * without the hash. It never rejects.
 */
export async function reportLead(
  lead: Pick<SalesLead, "intent" | "page" | "devices" | "email">,
): Promise<void> {
  if (!consented()) return;
  const params = {
    intent: lead.intent,
    from: lead.page,
    fleet_size: lead.devices,
  };
  if (!accepted("marketing")) {
    track({ event: "generate_lead", params });
    return;
  }
  try {
    const email_sha256 = await hashEmail(lead.email);
    track({ event: "generate_lead", params: { ...params, email_sha256 } });
  } catch (err) {
    console.error("analytics: the lead's email could not be hashed", err);
    track({ event: "generate_lead", params });
  }
}

/**
 * linkEvent names the event a click on a link to href sends: the Cloud sign-up, the form on
 * /demo, the recorded demo, the self-hosting quickstart and the GitHub repository each have one,
 * in either language, and any other link sends none.
 */
export function linkEvent(href: string): Tracked | null {
  if (isSignUpLink(href)) {
    return { event: "start_cloud_click", params: {} };
  }
  if (href === selfHostCommunity.href) {
    return { event: "self_host_click", params: {} };
  }
  if (href.startsWith(githubUrl)) {
    return { event: "github_click", params: {} };
  }
  const url = new URL(href, SITE);
  const path = withoutLocale(url.pathname);
  if (path === "/demo/watch" && href.startsWith("/")) {
    return {
      event: "watch_demo_click",
      params: { from: demoOrigin(url.search).page },
    };
  }
  if (path === "/demo" && href.startsWith("/")) {
    const { page, intent } = demoOrigin(url.search);
    return { event: "contact_click", params: { intent, from: page } };
  }
  return null;
}

function onLinkClick(handle: (link: HTMLAnchorElement) => void): () => void {
  const onClick = (e: MouseEvent) => {
    if (e.type === "auxclick" && e.button !== 1) return;
    const link =
      e.target instanceof Element ? e.target.closest("a[href]") : null;
    if (link instanceof HTMLAnchorElement) handle(link);
  };
  document.addEventListener("click", onClick);
  document.addEventListener("auxclick", onClick);
  return () => {
    document.removeEventListener("click", onClick);
    document.removeEventListener("auxclick", onClick);
  };
}

/**
 * trackLinkClicks listens on the document for clicks on links and sends the event linkEvent
 * names for each, so a page adds no code of its own to report its calls to action. A middle click,
 * which opens the link in a new tab, counts; a click with any other non-primary button does not.
 * A language switch link, marked data-language-switch, sends nothing, though its path names the
 * same page in the other language. It returns the function that stops listening.
 */
export function trackLinkClicks(): () => void {
  return onLinkClick((link) => {
    if (link.hasAttribute("data-language-switch")) return;
    const tracked = linkEvent(link.getAttribute("href") ?? "");
    if (tracked) track(tracked);
  });
}

/**
 * passCookieChoiceToSignUp listens on the document for clicks on links to the Cloud sign-up and
 * adds the visitor's cookie choice to the navigation that click starts, as `consent`, in the form
 * consentParam gives, so the console applies it instead of asking again. It acts on a click and a
 * middle click, never another button, and puts the link's address back right after, so a copy of
 * the link never carries the choice. Before the visitor chose it leaves the link alone. It returns
 * the function that stops listening.
 */
export function passCookieChoiceToSignUp(): () => void {
  return onLinkClick((link) => {
    const categories = acceptedCategories();
    if (categories === null) return;
    if (!isSignUpLink(link.getAttribute("href") ?? "")) return;
    const original = link.getAttribute("href") ?? "";
    const url = new URL(link.href);
    url.searchParams.set("consent", consentParam(categories));
    link.href = url.toString();
    setTimeout(() => link.setAttribute("href", original));
  });
}

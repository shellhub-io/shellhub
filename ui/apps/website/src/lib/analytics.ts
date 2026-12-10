import {
  consentStorageKey,
  demoOrigin,
  githubUrl,
  selfHostCommunity,
  signupUrl,
} from "@/links";
import type { Intent } from "@/lib/salesLead";
import { SITE } from "@/lib/site";

/**
 * AnalyticsEvents maps each event the site sends to Google Tag Manager to its parameters. from is
 * the page label a link to /demo carries (pricing, landing, demo-exit), never a path: GA4 records
 * the path every event happened on as page_location by itself.
 */
export interface AnalyticsEvents {
  generate_lead: { intent: Intent; from: string; fleet_size: string };
  form_start: { intent: Intent; from: string };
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
    dataLayer?: Record<string, unknown>[];
  }
}

function consented(): boolean {
  try {
    return localStorage.getItem(consentStorageKey) === "granted";
  } catch {
    return false;
  }
}

/**
 * track pushes an event onto the Tag Manager data layer when the visitor has accepted cookies,
 * and does nothing otherwise, so a visitor who rejected or has not answered sends nothing.
 */
export function track({ event, params }: Tracked): void {
  if (!consented()) return;
  (window.dataLayer ??= []).push({ event, ...params });
}

/**
 * linkEvent names the event a click on a link to href sends: the Cloud sign-up, the form on
 * /demo, the recorded demo, the self-hosting quickstart and the GitHub repository each have one,
 * and any other link sends none.
 */
export function linkEvent(href: string): Tracked | null {
  if (href === signupUrl) {
    return { event: "start_cloud_click", params: {} };
  }
  if (href === selfHostCommunity.href) {
    return { event: "self_host_click", params: {} };
  }
  if (href.startsWith(githubUrl)) {
    return { event: "github_click", params: {} };
  }
  const url = new URL(href, SITE);
  if (url.pathname === "/demo/watch" && href.startsWith("/")) {
    return {
      event: "watch_demo_click",
      params: { from: demoOrigin(url.search).page },
    };
  }
  if (url.pathname === "/demo" && href.startsWith("/")) {
    const { page, intent } = demoOrigin(url.search);
    return { event: "contact_click", params: { intent, from: page } };
  }
  return null;
}

/**
 * trackLinkClicks listens on the document for clicks on links and sends the event linkEvent
 * names for each, so a page adds no code of its own to report its calls to action. A middle click,
 * which opens the link in a new tab, counts; a click with any other non-primary button does not.
 * It returns the function that stops listening.
 */
export function trackLinkClicks(): () => void {
  const onClick = (e: MouseEvent) => {
    if (e.type === "auxclick" && e.button !== 1) return;
    const link =
      e.target instanceof Element ? e.target.closest("a[href]") : null;
    const href = link?.getAttribute("href");
    if (!href) return;
    const tracked = linkEvent(href);
    if (tracked) track(tracked);
  };
  document.addEventListener("click", onClick);
  document.addEventListener("auxclick", onClick);
  return () => {
    document.removeEventListener("click", onClick);
    document.removeEventListener("auxclick", onClick);
  };
}

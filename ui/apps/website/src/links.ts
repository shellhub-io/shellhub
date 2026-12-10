import type { Intent } from "@/lib/salesLead";
import { baseLocale, type Locale } from "@/lib/locale";
import { m } from "@/paraglide/messages";
import { SITE } from "@/lib/site";

const devDomain = import.meta.env.PUBLIC_SHELLHUB_DOMAIN || "localhost";

/**
 * The console origin: the dev stack's under the dev server, ShellHub Cloud in a build, which is
 * where every sign-up and sign-in on the public site goes.
 */
export const consoleUrl = import.meta.env.DEV
  ? `http://${devDomain}`
  : "https://cloud.shellhub.io";
/**
 * The docs origin. A cross-origin link, so it opens as a full page load on the other origin.
 */
export const docsUrl = import.meta.env.DEV
  ? `http://docs.${devDomain}`
  : "https://docs.shellhub.io";
/**
 * This site's own origin, which the shared footer needs to build the links that stay here.
 */
export const websiteUrl = import.meta.env.DEV
  ? `http://website.${devDomain}`
  : SITE;
/**
 * The public repository, linked by GithubStarsButton with its star count.
 */
export const githubUrl = "https://github.com/shellhub-io/shellhub";

/**
 * The public status page, and the endpoint of its overview that reports the overall state. The
 * page is a OneUptime instance; its id is what the page's own domain lookup returns.
 */
export const statusPage = {
  url: "https://status.shellhub.io",
  overview:
    "https://status.shellhub.io/status-page-api/overview/2b50bfe8-dfa8-4b99-a59c-029cdbf9751f",
};
/**
 * Where every sign-in call to action points.
 */
export const loginUrl = `${consoleUrl}/login`;
/**
 * Where every sign-up call to action points.
 */
export const signupUrl = `${consoleUrl}/sign-up`;
/**
 * The site's main call to action in locale: sign up on Cloud.
 */
export const startOnCloud = (locale: Locale = baseLocale) => ({
  label: m.action_start_free({}, { locale }),
  href: signupUrl,
});
/**
 * The way into the free Community edition: the docs' quickstart for running the server on your
 * own machine.
 */
export const selfHostCommunity = {
  label: "Self-host Community",
  href: `${docsUrl}/selfhosted/quickstart`,
};
const MAX_FROM = 64;
const demoHref = (from: string, intent: Intent): string => {
  const query = new URLSearchParams({ from });
  if (intent === "sales") query.set("intent", "sales");
  return `/demo?${query.toString()}`;
};
/**
 * The page demoOrigin names when a link carries no from: a visitor who typed the address.
 */
export const DIRECT_VISIT = "direct";
/**
 * Reads what a link to /demo said, from the page's query string: intent=sales asks for sales and
 * any other intent, or none, for a demo; from names the page that linked there, cut to 64
 * characters, and an empty or missing from reads as DIRECT_VISIT.
 */
export function demoOrigin(search: string): { page: string; intent: Intent } {
  const query = new URLSearchParams(search);
  return {
    page: query.get("from")?.slice(0, MAX_FROM) || DIRECT_VISIT,
    intent: query.get("intent") === "sales" ? "sales" : "demo",
  };
}
/**
 * The recorded demo at /demo/watch, with from naming the page that sent the visitor. The page
 * offers the way to sales to everyone but from=email, the link the team sends to whoever already
 * asked for a demo.
 */
export const watchDemo = (from: string): string =>
  `/demo/watch?${new URLSearchParams({ from }).toString()}`;
/**
 * An action that takes a visitor to the form on /demo: its button label and the path, with the
 * page it came from and, for sales, the intent.
 */
export interface ContactAction {
  label: string;
  to: string;
}
/**
 * The "Request a demo" action in locale, for a page where the visitor is still looking. from
 * names that page, so the request says where it came from.
 */
export const requestDemo = (
  from: string,
  locale: Locale = baseLocale,
): ContactAction => ({
  label: m.action_request_demo({}, { locale }),
  to: demoHref(from, "demo"),
});
/**
 * The "Talk to sales" action in locale, for a page where the visitor is ready to buy: the same
 * form, asked for sales. from names that page, so the request says where it came from.
 */
export const talkToSales = (
  from: string,
  locale: Locale = baseLocale,
): ContactAction => ({
  label: m.action_talk_to_sales({}, { locale }),
  to: demoHref(from, "sales"),
});
/**
 * Whether a navigation href leaves the site. A path starting with "/" stays on it; anything else,
 * the docs and the console included, is another origin.
 */
export const isExternal = (href: string): boolean => !href.startsWith("/");

/**
 * The fragment that reopens the cookie banner: a link whose href ends with it opens the banner
 * instead of navigating, and a page loaded with it shows the banner.
 */
export const cookieSettingsHash = "#cookie-settings";

/**
 * The localStorage key that holds the visitor's cookie choice, "granted" or "denied"; with no
 * entry the visitor has not answered.
 */
export const consentStorageKey = "cookie-consent";

import { getConfig, type Edition } from "@/env";

/**
 * What the running edition offers. Each field is one product rule, decided here once, so a
 * feature asks for the rule it depends on instead of naming editions.
 *
 * - paid: multi-factor authentication, session recording, the server-side vault, firewall rules,
 *   web endpoints, the admin console, namespaces created from the console, and AI clients that
 *   connect over the MCP endpoint's OAuth sign-in, meaning the consent page and Connected apps.
 *   Without it, namespaces are created with the admin CLI.
 * - selfService: public sign-up, password reset and confirmation by email, invitations sent by
 *   email, and deleting one's own account.
 * - billing: the namespace subscription, meaning billing settings, the device chooser, the support
 *   chat, and a 402 that means the subscription refused the request.
 * - instanceLicense: the instance licence and its sign-in settings, meaning the licence pages and
 *   banner, SAML sign-in, and users awaiting approval.
 * - identityProviders: sign-in and sign-up through the identity providers the server brokers, one
 *   button each: an instance's own directory on enterprise, the social providers on cloud.
 * - setupWizard: the first-run wizard that creates the instance's administrator.
 * - onboardingSurvey: the survey a new account answers on first sign-in.
 * - marketingTags: Google Tag Manager on the sign-up pages, and on the sign-in page when a provider
 *   sign-in creates the account, after consent, so the website's analytics and ads count the
 *   accounts they bring.
 */
export interface EditionFeatures {
  paid: boolean;
  selfService: boolean;
  billing: boolean;
  instanceLicense: boolean;
  identityProviders: boolean;
  setupWizard: boolean;
  onboardingSurvey: boolean;
  marketingTags: boolean;
}

const FEATURES: Record<Edition, EditionFeatures> = {
  community: {
    paid: false,
    selfService: false,
    billing: false,
    instanceLicense: false,
    identityProviders: false,
    setupWizard: true,
    onboardingSurvey: true,
    marketingTags: false,
  },
  enterprise: {
    paid: true,
    selfService: false,
    billing: false,
    instanceLicense: true,
    identityProviders: true,
    setupWizard: true,
    onboardingSurvey: false,
    marketingTags: false,
  },
  cloud: {
    paid: true,
    selfService: true,
    billing: true,
    instanceLicense: false,
    identityProviders: true,
    setupWizard: false,
    onboardingSurvey: true,
    marketingTags: true,
  },
};

/**
 * The features of the edition getConfig reports. Like getConfig, it answers for the community
 * edition until loadConfig has resolved.
 */
export function features(): EditionFeatures {
  return FEATURES[getConfig().edition];
}

/** The public pricing page every upgrade prompt links to. */
export const PRICING_URL = "https://www.shellhub.io/pricing";

import { Squares2X2Icon } from "@heroicons/react/24/outline";
import type { FooterColumn } from "@shellhub/design-system/components";
import { cookieSettingsHash, docsUrl } from "@/links";
import { localeHref, type Locale } from "@/lib/locale";
import { m } from "@/paraglide/messages";
import { featureGroups } from "@/views/product/features";
import { cases } from "@/views/solutions/cases";

const ICON = "size-4 text-text-secondary";

/**
 * One entry of a navigation dropdown. desc is shown beneath the label on desktop and dropped on
 * mobile, where there is no room for it.
 */
export interface DropdownItem {
  label: string;
  href: string;
  desc: string;
  icon: React.ReactNode;
}

/**
 * A navigation entry: either a link that goes straight somewhere, or a dropdown holding several.
 * The kind tag is what both the desktop bar and the mobile sheet switch on. A dropdown can open
 * with an overview entry, the page its items are anchors of.
 */
export type NavEntry =
  | { kind: "link"; label: string; href: string }
  | {
      kind: "dropdown";
      label: string;
      items: DropdownItem[];
      overview?: DropdownItem;
    };

/**
 * The site navigation in locale, in order, with hrefs written for the English site; NavAnchor
 * turns each into the one the page's language links to. Desktop and mobile both render from
 * this, so an entry added here appears in both and cannot drift between them. The feature and
 * use-case items keep their English names until those pages are translated.
 */
export const navEntries = (locale: Locale): NavEntry[] => [
  {
    kind: "dropdown",
    label: m.nav_product({}, { locale }),
    overview: {
      label: m.nav_all_features({}, { locale }),
      href: "/product",
      desc: m.nav_all_features_desc({}, { locale }),
      icon: <Squares2X2Icon className={ICON} />,
    },
    items: [
      ...featureGroups.map((g) => ({
        label: g.name,
        href: `/product#${g.slug}`,
        desc: g.menu,
        icon: <g.menuIcon className={ICON} />,
      })),
    ],
  },
  {
    kind: "dropdown",
    label: m.nav_use_cases({}, { locale }),
    overview: {
      label: m.nav_all_use_cases({}, { locale }),
      href: "/use-cases",
      desc: m.nav_all_use_cases_desc({}, { locale }),
      icon: <Squares2X2Icon className={ICON} />,
    },
    items: cases.map((c) => ({
      label: c.name,
      href: `/use-cases#${c.slug}`,
      desc: c.menu,
      icon: <c.menuIcon className={ICON} />,
    })),
  },
  { kind: "link", label: m.nav_pricing({}, { locale }), href: "/pricing" },
  { kind: "link", label: m.nav_docs({}, { locale }), href: docsUrl },
];

/**
 * The line under the logo in the footer of every page, in locale.
 */
export const footerTagline = (locale: Locale): string =>
  m.footer_tagline({}, { locale });

/**
 * The footer's link columns in locale: one per navigation dropdown, its overview first, then a
 * Resources column with the plain navigation links, Getting started, Enterprise, About and Help,
 * then Legal. The footer renders plain anchors, so each href already points at the page in
 * locale where one exists.
 */
export const footerColumns = (locale: Locale): FooterColumn[] =>
  footerColumnsIn(locale).map((column) => ({
    ...column,
    links: column.links.map((link) => ({
      ...link,
      href: localeHref(link.href, locale),
    })),
  }));

const footerColumnsIn = (locale: Locale): FooterColumn[] => [
  ...navEntries(locale).flatMap((e) =>
    e.kind === "dropdown"
      ? [
          {
            title: e.label,
            links: [...(e.overview ? [e.overview] : []), ...e.items].map(
              (i) => ({ label: i.label, href: i.href }),
            ),
          },
        ]
      : [],
  ),
  {
    title: m.footer_resources({}, { locale }),
    links: [
      ...navEntries(locale).flatMap((e) =>
        e.kind === "link" ? [{ label: e.label, href: e.href }] : [],
      ),
      {
        label: m.footer_getting_started({}, { locale }),
        href: "/getting-started",
      },
      { label: m.footer_enterprise({}, { locale }), href: "/enterprise" },
      { label: m.footer_about({}, { locale }), href: "/about" },
      { label: m.footer_help({}, { locale }), href: "/help" },
    ],
  },
  {
    title: m.footer_legal({}, { locale }),
    links: [
      { label: m.footer_all_legal({}, { locale }), href: "/legal" },
      { label: m.footer_terms({}, { locale }), href: "/legal/terms" },
      {
        label: m.footer_privacy({}, { locale }),
        href: "/legal/privacy-policy",
      },
      { label: m.footer_dpa({}, { locale }), href: "/legal/dpa" },
      {
        label: m.footer_cookie_settings({}, { locale }),
        href: `/legal/privacy-policy${cookieSettingsHash}`,
      },
    ],
  },
];

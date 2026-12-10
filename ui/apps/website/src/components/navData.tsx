import { Squares2X2Icon } from "@heroicons/react/24/outline";
import type { FooterColumn } from "@shellhub/design-system/components";
import { cookieSettingsHash, docsUrl } from "@/links";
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
 * The site navigation, in order. Desktop and mobile both render from this, so an entry added
 * here appears in both and cannot drift between them.
 */
export const navEntries: NavEntry[] = [
  {
    kind: "dropdown",
    label: "Product",
    overview: {
      label: "All features",
      href: "/product",
      desc: "Everything ShellHub does",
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
    label: "Use cases",
    overview: {
      label: "All use cases",
      href: "/use-cases",
      desc: "Every problem ShellHub solves",
      icon: <Squares2X2Icon className={ICON} />,
    },
    items: cases.map((c) => ({
      label: c.name,
      href: `/use-cases#${c.slug}`,
      desc: c.menu,
      icon: <c.menuIcon className={ICON} />,
    })),
  },
  { kind: "link", label: "Pricing", href: "/pricing" },
  { kind: "link", label: "Docs", href: docsUrl },
];

/**
 * The line under the logo in the footer of every page.
 */
export const footerTagline =
  "An SSH gateway for devices you cannot reach directly.";

/**
 * The footer's link columns: one per navigation dropdown, its overview first, then a Resources
 * column with the plain navigation links, Getting started, Enterprise, About and Help.
 */
export const footerColumns: FooterColumn[] = [
  ...navEntries.flatMap((e) =>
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
    title: "Resources",
    links: [
      ...navEntries.flatMap((e) =>
        e.kind === "link" ? [{ label: e.label, href: e.href }] : [],
      ),
      { label: "Getting started", href: "/getting-started" },
      { label: "Enterprise", href: "/enterprise" },
      { label: "About", href: "/about" },
      { label: "Help", href: "/help" },
    ],
  },
  {
    title: "Legal",
    links: [
      { label: "All legal documents", href: "/legal" },
      { label: "Terms of service", href: "/legal/terms" },
      { label: "Privacy policy", href: "/legal/privacy-policy" },
      { label: "Data processing agreement", href: "/legal/dpa" },
      {
        label: "Cookie settings",
        href: `/legal/privacy-policy${cookieSettingsHash}`,
      },
    ],
  },
];

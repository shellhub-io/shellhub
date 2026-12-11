import {
  GithubIcon,
  LinkedinIcon,
  ShellHubLogo,
  YoutubeIcon,
} from "../primitives/icons";

const SOCIAL_LINKS = [
  {
    label: "GitHub",
    href: "https://github.com/shellhub-io/shellhub",
    Icon: GithubIcon,
  },
  {
    label: "LinkedIn",
    href: "https://www.linkedin.com/company/shellhub-ssh",
    Icon: LinkedinIcon,
  },
  {
    label: "YouTube",
    href: "https://www.youtube.com/@shellhub-io",
    Icon: YoutubeIcon,
  },
];
const CURRENT_YEAR = new Date().getFullYear();

type FooterApp = "website" | "docs";

/**
 * One column of footer links under a title. An href starting with "/" stays inside the app that
 * renders the footer.
 */
export interface FooterColumn {
  title: string;
  links: { label: string; href: string }[];
}

const DEFAULT_TAGLINE =
  "The open source SSH gateway for remote access to Linux devices.";

const columnsFor = (websiteUrl: string, docsUrl: string): FooterColumn[] => [
  {
    title: "Product",
    links: [
      { label: "Features", href: `${websiteUrl}/product` },
      { label: "Pricing", href: `${websiteUrl}/pricing` },
    ],
  },
  {
    title: "Resources",
    links: [
      { label: "Documentation", href: docsUrl },
      { label: "Getting Started", href: `${docsUrl}/get-started` },
    ],
  },
];

interface FooterProps {
  app?: FooterApp;
  linkComponent?: React.ElementType;
  websiteUrl?: string;
  docsUrl?: string;
  columns?: FooterColumn[];
  tagline?: string;
  status?: React.ReactNode;
  rightsReserved?: string;
  homeHref?: string;
}

function isSameApp(href: string, origin: string) {
  return href.startsWith("/") || href.startsWith(origin);
}

/**
 * Site footer shared by the website and the docs. app names which of the two is rendering it,
 * so a link that stays inside that app can be routed by linkComponent while a link crossing
 * to the other origin stays a plain anchor and reloads. columns and tagline replace the default
 * link columns and the line under the logo. status, when given, opens the bottom row before the
 * copyright line, for an app that can show the live state of its service. rightsReserved is the
 * sentence after the company name, and homeHref the logo's link, both for a page in another
 * language.
 */
export function Footer({
  app = "website",
  linkComponent: Link = "a",
  websiteUrl = "https://shellhub.io",
  docsUrl = "https://docs.shellhub.io",
  columns = columnsFor(websiteUrl, docsUrl),
  tagline = DEFAULT_TAGLINE,
  status,
  rightsReserved = "All rights reserved.",
  homeHref = websiteUrl,
}: FooterProps) {
  const origin = app === "docs" ? docsUrl : websiteUrl;
  const linkCls =
    "text-text-secondary hover:text-text-primary transition-colors";

  return (
    <footer className="border-t border-border pt-14">
      <div className="max-w-7xl mx-auto px-8">
        <div className="flex flex-wrap gap-10 mb-10">
          <div className="w-full md:flex-[2]">
            <Link href={homeHref} className="inline-block mb-4">
              <ShellHubLogo className="h-8" />
            </Link>
            <p className="text-xs text-text-secondary max-w-[220px] leading-relaxed">
              {tagline}
            </p>
          </div>
          {columns.map((col) => (
            <div key={col.title} className="flex-1 min-w-[140px] text-xs">
              <h5 className="text-2xs font-mono font-semibold uppercase tracking-[0.15em] text-text-secondary mb-3">
                {col.title}
              </h5>
              <ul className="space-y-1.5">
                {col.links.map((l) => (
                  <li key={l.label}>
                    {isSameApp(l.href, origin) ? (
                      <Link href={l.href} className={linkCls}>
                        {l.label}
                      </Link>
                    ) : (
                      <a
                        href={l.href}
                        className={linkCls}
                        target="_blank"
                        rel="noopener noreferrer"
                      >
                        {l.label}
                      </a>
                    )}
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>
      </div>

      <div className="border-t border-border py-6">
        <div className="max-w-7xl mx-auto px-8">
          <div className="flex flex-col sm:flex-row justify-between items-center gap-4">
            <div className="flex flex-col sm:flex-row items-center gap-x-6 gap-y-3">
              {status}
              <span
                suppressHydrationWarning
                className="text-2xs font-mono text-text-secondary"
              >
                &copy; {CURRENT_YEAR}{" "}
                <a
                  href="https://ossystems.tech"
                  className={linkCls}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  O.S. Systems Software LTDA
                </a>
                . {rightsReserved}
              </span>
            </div>
            <div className="flex gap-4">
              {SOCIAL_LINKS.map(({ label, href, Icon }) => (
                <a
                  key={label}
                  href={href}
                  className={linkCls}
                  aria-label={label}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  <Icon className="w-4 h-4" />
                </a>
              ))}
            </div>
          </div>
        </div>
      </div>
    </footer>
  );
}

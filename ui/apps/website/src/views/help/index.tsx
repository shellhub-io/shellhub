import type { ComponentType, SVGProps } from "react";
import {
  ArrowTopRightOnSquareIcon,
  ChevronRightIcon,
} from "@heroicons/react/24/outline";
import IconBookOpenText from "~icons/ph/book-open-text-duotone";
import IconChatCircleText from "~icons/ph/chat-circle-text-duotone";
import IconGithubLogo from "~icons/ph/github-logo-duotone";
import IconPulse from "~icons/ph/pulse-duotone";
import IconRocket from "~icons/ph/rocket-launch-duotone";
import IconShieldCheck from "~icons/ph/shield-check-duotone";
import { SiteLayout } from "@/components";
import { PageGlow } from "@/components/Glow";
import { PageTitle } from "@/components/PageTitle";
import { IconTile } from "@/components/IconTile";
import { useLocale } from "@/components/useLocale";
import { NavAnchor } from "@/components/NavAnchor";
import { TextLink } from "@/components/TextLink";
import {
  consoleUrl,
  docsUrl,
  githubUrl,
  isExternal,
  statusPage,
  talkToSales,
} from "@/links";
import { localeHref, type Locale } from "@/lib/locale";
import { m } from "@/paraglide/messages";

const CONTACT_EMAIL = "contact@shellhub.io";

interface Channel {
  icon: ComponentType<SVGProps<SVGSVGElement>>;
  title: string;
  body: string;
  href: string;
  action: string;
}

const channels = (locale: Locale): Channel[] => [
  {
    icon: IconBookOpenText,
    title: m.help_docs_title({}, { locale }),
    body: m.help_docs_body({}, { locale }),
    href: docsUrl,
    action: m.help_docs_action({}, { locale }),
  },
  {
    icon: IconRocket,
    title: m.help_start_title({}, { locale }),
    body: m.help_start_body({}, { locale }),
    href: "/getting-started",
    action: m.help_start_action({}, { locale }),
  },
  {
    icon: IconChatCircleText,
    title: m.help_support_title({}, { locale }),
    body: m.help_support_body({}, { locale }),
    href: consoleUrl,
    action: m.help_support_action({}, { locale }),
  },
  {
    icon: IconGithubLogo,
    title: m.help_community_title({}, { locale }),
    body: m.help_community_body({}, { locale }),
    href: `${githubUrl}/discussions`,
    action: m.help_community_action({}, { locale }),
  },
  {
    icon: IconPulse,
    title: m.help_status_title({}, { locale }),
    body: m.help_status_body({}, { locale }),
    href: statusPage.url,
    action: m.help_status_action({}, { locale }),
  },
  {
    icon: IconShieldCheck,
    title: m.help_security_title({}, { locale }),
    body: m.help_security_body({}, { locale }),
    href: `${githubUrl}/security/advisories/new`,
    action: m.help_security_action({}, { locale }),
  },
];

function LinkMark({ external }: { external: boolean }) {
  const locale = useLocale();
  return external ? (
    <>
      <ArrowTopRightOnSquareIcon
        aria-hidden="true"
        className="h-4 w-4 shrink-0 transition-transform group-hover:-translate-y-0.5 group-hover:translate-x-0.5"
      />
      <span className="sr-only">{m.link_opens_new_tab({}, { locale })}</span>
    </>
  ) : (
    <ChevronRightIcon
      aria-hidden="true"
      className="h-4 w-4 shrink-0 transition-transform group-hover:translate-x-0.5"
    />
  );
}

function ChannelCard({ channel }: { channel: Channel }) {
  const external = isExternal(channel.href);
  return (
    <NavAnchor
      href={channel.href}
      className="group flex flex-col rounded-2xl border border-border bg-card p-6 transition-colors hover:border-primary/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/40 sm:p-8"
    >
      <IconTile icon={channel.icon} big />
      <span className="mt-5 block text-xl font-semibold text-text-primary group-hover:text-primary">
        {channel.title}
      </span>
      <span className="mt-2 block flex-1 text-sm leading-relaxed text-text-secondary">
        {channel.body}
      </span>
      <span className="mt-5 flex items-center gap-1.5 text-sm font-medium text-primary">
        {channel.action}
        <LinkMark external={external} />
      </span>
    </NavAnchor>
  );
}

/**
 * Help renders /help, which sends each kind of question to where it is answered: the docs, getting
 * started, support for customers, the community on GitHub, the ShellHub Cloud status page, a
 * vulnerability report and the sales form on /demo. Anything else goes to an email address.
 */
export default function Help() {
  const locale = useLocale();
  const sales = talkToSales("help");

  return (
    <SiteLayout>
      <section className="relative overflow-clip pt-28 sm:pt-32">
        <PageGlow />
        <div className="relative mx-auto max-w-6xl px-4 pb-24 sm:px-8">
          <PageTitle>{m.help_title({}, { locale })}</PageTitle>

          <div className="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {channels(locale).map((c) => (
              <ChannelCard key={c.title} channel={c} />
            ))}
            <a
              href={localeHref(sales.to, locale)}
              className="group flex flex-col gap-6 rounded-2xl border border-primary/30 bg-primary/[0.06] p-8 transition-colors hover:border-primary/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/40 sm:col-span-full sm:flex-row sm:items-center sm:p-10"
            >
              <div className="flex-1">
                <p className="text-sm font-medium text-primary">
                  {m.help_sales_eyebrow({}, { locale })}
                </p>
                <h2 className="mt-2 text-3xl font-semibold tracking-tight">
                  {m.help_sales_title({}, { locale })}
                </h2>
                <p className="mt-3 max-w-xl text-text-secondary">
                  {m.help_sales_body({}, { locale })}
                </p>
              </div>
              <span className="inline-flex shrink-0 items-center gap-2 self-start rounded-lg bg-primary px-5 py-3 font-medium text-white sm:self-center">
                {m.action_talk_to_sales({}, { locale })}
                <LinkMark external={false} />
              </span>
            </a>
          </div>

          <div className="mt-16">
            <h2 className="text-2xl font-semibold">
              {m.help_more_title({}, { locale })}
            </h2>
            <p className="mt-2 text-text-secondary">
              {m.help_more_body({}, { locale })}{" "}
              <TextLink href={`mailto:${CONTACT_EMAIL}`}>
                {CONTACT_EMAIL}
              </TextLink>
              .
            </p>
          </div>
        </div>
      </section>
    </SiteLayout>
  );
}

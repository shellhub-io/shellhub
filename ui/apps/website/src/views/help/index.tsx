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

const CONTACT_EMAIL = "contact@shellhub.io";

interface Channel {
  icon: ComponentType<SVGProps<SVGSVGElement>>;
  title: string;
  body: string;
  href: string;
  action: string;
}

const CHANNELS: Channel[] = [
  {
    icon: IconBookOpenText,
    title: "Documentation",
    body: "Installing ShellHub, connecting devices and running your own server.",
    href: docsUrl,
    action: "Read the docs",
  },
  {
    icon: IconRocket,
    title: "Getting started",
    body: "Create a Cloud account or install Community, then connect your first device.",
    href: "/getting-started",
    action: "Get started",
  },
  {
    icon: IconChatCircleText,
    title: "Support for customers",
    body: "ShellHub Cloud subscribers chat with the team from the console. Enterprise customers use the channel in their contract.",
    href: consoleUrl,
    action: "Open the console",
  },
  {
    icon: IconGithubLogo,
    title: "Community",
    body: "Questions and ideas in GitHub Discussions, read by the engineers who build ShellHub.",
    href: `${githubUrl}/discussions`,
    action: "GitHub Discussions",
  },
  {
    icon: IconPulse,
    title: "ShellHub Cloud status",
    body: "Whether the service is up right now, and the history of past incidents.",
    href: statusPage.url,
    action: "See the status",
  },
  {
    icon: IconShieldCheck,
    title: "Report a vulnerability",
    body: "Privately, through a GitHub security advisory, never in a public issue.",
    href: `${githubUrl}/security/advisories/new`,
    action: "Open an advisory",
  },
];

function LinkMark({ external }: { external: boolean }) {
  return external ? (
    <>
      <ArrowTopRightOnSquareIcon
        aria-hidden="true"
        className="h-4 w-4 shrink-0 transition-transform group-hover:-translate-y-0.5 group-hover:translate-x-0.5"
      />
      <span className="sr-only">(opens in a new tab)</span>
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
  const sales = talkToSales("help");

  return (
    <SiteLayout>
      <section className="relative overflow-clip pt-28 sm:pt-32">
        <PageGlow />
        <div className="relative mx-auto max-w-6xl px-4 pb-24 sm:px-8">
          <PageTitle>How can we help?</PageTitle>

          <div className="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {CHANNELS.map((c) => (
              <ChannelCard key={c.title} channel={c} />
            ))}
            <a
              href={sales.to}
              className="group flex flex-col gap-6 rounded-2xl border border-primary/30 bg-primary/[0.06] p-8 transition-colors hover:border-primary/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/40 sm:col-span-full sm:flex-row sm:items-center sm:p-10"
            >
              <div className="flex-1">
                <p className="text-sm font-medium text-primary">
                  Thinking about ShellHub for your company?
                </p>
                <h2 className="mt-2 text-3xl font-semibold tracking-tight">
                  Let's talk about your fleet
                </h2>
                <p className="mt-3 max-w-xl text-text-secondary">
                  Plans for a larger fleet, a dedicated server run by us or
                  ShellHub on your own infrastructure.
                </p>
              </div>
              <span className="inline-flex shrink-0 items-center gap-2 self-start rounded-lg bg-primary px-5 py-3 font-medium text-white sm:self-center">
                {sales.label}
                <LinkMark external={false} />
              </span>
            </a>
          </div>

          <div className="mt-16">
            <h2 className="text-2xl font-semibold">Still need help?</h2>
            <p className="mt-2 text-text-secondary">
              Press, partnerships, privacy or anything else: write to{" "}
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

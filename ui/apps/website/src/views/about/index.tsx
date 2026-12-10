import { SiteLayout } from "@/components";
import { PageSection, RuledGrid } from "@/components/PageBlocks";
import { TextLink } from "@/components/TextLink";
import { githubUrl, signupUrl, talkToSales } from "@/links";
import { CTA } from "@/views/landing/CTA";
import { PageHero } from "@/views/solutions/CasePage";
import { Timeline, type Milestone } from "./Timeline";

const UPDATEHUB = "https://updatehub.io";
const OSSYSTEMS = "https://ossystems.tech";
const YOCTO = "https://www.yoctoproject.org";
const ZEPHYR = "https://www.zephyrproject.org";
const META_FREESCALE = "https://github.com/Freescale/meta-freescale";
const DEBIAN = "https://www.debian.org";
const HACKER_NEWS = "https://news.ycombinator.com/item?id=22163600";

const TIMELINE: Milestone[] = [
  [
    "2002",
    <>
      Otavio Salvador founds{" "}
      <TextLink quiet href={OSSYSTEMS}>
        O.S. Systems
      </TextLink>{" "}
      in Pelotas. The first work is custom{" "}
      <TextLink quiet href={DEBIAN}>
        Debian
      </TextLink>
      -based distributions.
    </>,
    "light",
  ],
  [
    "2008",
    <>
      O.S. Systems joins the{" "}
      <TextLink quiet href="https://www.openembedded.org">
        OpenEmbedded
      </TextLink>{" "}
      community.
    </>,
  ],
  [
    "2010",
    <>
      First contributions to the{" "}
      <TextLink quiet href={YOCTO}>
        Yocto Project
      </TextLink>
      , in the year the project starts.
    </>,
  ],
  [
    "2011",
    <>
      O.S. Systems becomes the maintainer of the Freescale ARM board support
      layer, now{" "}
      <TextLink quiet href={META_FREESCALE}>
        meta-freescale
      </TextLink>
      , with a commit in it every year since.
    </>,
  ],
  [
    "2012",
    <>
      <TextLink quiet href={`${OSSYSTEMS}/products/#oel`}>
        O.S. Systems Embedded Linux
      </TextLink>{" "}
      starts, the company's own Yocto Project platform.
    </>,
  ],
  [
    "2017",
    <>
      O.S. Systems launches{" "}
      <TextLink quiet href={UPDATEHUB}>
        UpdateHub
      </TextLink>
      , an over-the-air update service for embedded Linux devices.
    </>,
  ],
  [
    "2018",
    <>
      <TextLink quiet href={UPDATEHUB}>
        UpdateHub
      </TextLink>{" "}
      support enters the{" "}
      <TextLink quiet href={ZEPHYR}>
        Zephyr Project
      </TextLink>{" "}
      upstream.
    </>,
  ],
  [
    "2020",
    <>
      <TextLink quiet href={githubUrl}>
        ShellHub
      </TextLink>{" "}
      is released as open source. Announced on{" "}
      <TextLink quiet href={HACKER_NEWS}>
        Hacker News
      </TextLink>
      , it passes 100 stars on GitHub in its first days.
    </>,
    "strong",
  ],
  [
    "2021",
    "The first ShellHub Enterprise instance managed by O.S. Systems starts running for a customer.",
    "light",
  ],
  [
    "2022",
    <>
      <TextLink quiet href={signupUrl}>
        ShellHub Cloud
      </TextLink>{" "}
      opens as a hosted service.
    </>,
    "light",
  ],
  ["2023", "ShellHub passes 1,000 stars on GitHub."],
  [
    "Today",
    <>
      We are building ShellHub for{" "}
      <TextLink quiet href="/use-cases#ai-agents">
        AI agents
      </TextLink>{" "}
      as well as people, for the agentic era of operations.
    </>,
    "light",
  ],
];

const STATS: [value: string, label: string, href?: string][] = [
  ["150,000+", "devices reached through ShellHub"],
  ["2M+", "downloads of the ShellHub agent"],
  ["50,000+", "downloads of the ShellHub server"],
  ["6,000+", "ShellHub Cloud users"],
  ["50+", "countries using ShellHub"],
  ["2,000+", "stars on GitHub", githubUrl],
];

const TESTIMONIALS: {
  quote: string;
  name: string;
  role: string;
  company: string;
  url?: string;
}[] = [
  {
    quote:
      "The tool allows the Engineering team to do a much more effective monitoring of the devices in the field, reducing our travel demands and enabling instant analysis of internal and field situations.",
    name: "Brandon Stuart",
    role: "CFO",
    company: "FLUID",
  },
  {
    quote:
      "We are very happy with ShellHub and it has been an important addition to our product. It has been reliable and worked on all occasions till now.",
    name: "Bhavya Tiwari",
    role: "Software Engineer",
    company: "Lucid Drone",
    url: "https://www.lucidbots.com",
  },
  {
    quote:
      "It gives me second-level access to modules in the field, for support and development. It is a good way to reduce my time in case of trouble.",
    name: "Andreas Freund",
    role: "Head of Development & Support",
    company: "ASKOMA AG",
    url: "https://www.askoma.com",
  },
  {
    quote:
      "The tool allows the Engineering team to do a much more effective monitoring of the devices in the field, reducing our travel demands and enabling instant analysis of internal and field situations.",
    name: "Adenilson Mumbelli",
    role: "Tech Lead, Embedded Software",
    company: "Inobram",
    url: "https://inobram.com.br",
  },
];

/**
 * About renders who makes ShellHub: O.S. Systems, its embedded Linux work and its founder, how
 * ShellHub started, a timeline from the company's founding to where ShellHub is heading, and
 * numbers and customer quotes from the field.
 */
export default function About() {
  return (
    <SiteLayout>
      <PageHero
        crumb="About"
        title="Built by embedded Linux engineers."
        lead="ShellHub is made by O.S. Systems, a company in Pelotas, Brazil, that has built and maintained embedded Linux for products on custom hardware since 2002."
        cta={{
          primary: talkToSales("about"),
          secondary: { label: "See the code", href: githubUrl, external: true },
        }}
      />

      <PageSection
        eyebrow="The company behind ShellHub"
        title="O.S. Systems, building embedded Linux since 2002"
        surface
      >
        <div className="mt-12">
          <RuledGrid
            items={[
              {
                title: "Embedded Linux for products",
                body: (
                  <>
                    We build board support packages, kernels and{" "}
                    <TextLink quiet href={YOCTO}>
                      Yocto Project
                    </TextLink>{" "}
                    builds for products on custom hardware, and keep them
                    supported for years.
                  </>
                ),
              },
              {
                title: "Maintainers upstream",
                body: (
                  <>
                    Our engineers hold public maintainer roles in the{" "}
                    <TextLink quiet href={YOCTO}>
                      Yocto Project
                    </TextLink>
                    , the{" "}
                    <TextLink quiet href={ZEPHYR}>
                      Zephyr Project
                    </TextLink>
                    , mainline{" "}
                    <TextLink quiet href="https://u-boot.org">
                      U-Boot
                    </TextLink>{" "}
                    and{" "}
                    <TextLink quiet href="https://github.com/NixOS/nixpkgs">
                      nixpkgs
                    </TextLink>
                    , each one checkable in a public repository.
                  </>
                ),
              },
              {
                title: "Otavio Salvador, founder and CTO",
                body: (
                  <>
                    Founded in 2002, the year he became a{" "}
                    <TextLink quiet href={DEBIAN}>
                      Debian
                    </TextLink>{" "}
                    Developer, and was release manager of the{" "}
                    <TextLink quiet href={`${DEBIAN}/devel/debian-installer/`}>
                      Debian Installer
                    </TextLink>{" "}
                    from 2008 to 2012. He maintains{" "}
                    <TextLink quiet href={META_FREESCALE}>
                      meta-freescale
                    </TextLink>{" "}
                    and co-authored the four editions of{" "}
                    <TextLink quiet href="https://www.amazon.com/dp/1806695073">
                      Embedded Linux Development Using Yocto Project
                    </TextLink>
                    .
                  </>
                ),
              },
            ]}
          />
        </div>
        <p className="mt-10 text-[15px] text-text-secondary">
          More about the company and its engineering work at{" "}
          <TextLink quiet href={OSSYSTEMS}>
            ossystems.tech
          </TextLink>
          .
        </p>
      </PageSection>

      <PageSection eyebrow="How it started" title="Built for a problem we had">
        <div className="mt-12">
          <RuledGrid
            items={[
              {
                title: "The problem",
                body: "Our embedded engineers needed to reach devices on customer networks, each one set up differently, to read logs and fix problems in the field.",
              },
              {
                title: "The first users",
                body: "A consulting customer needed the same thing at the time, so the team built ShellHub for both and put it in production.",
              },
              {
                title: "Open source",
                body: (
                  <>
                    In January 2020 it went out on{" "}
                    <TextLink quiet href={githubUrl}>
                      GitHub
                    </TextLink>{" "}
                    and{" "}
                    <TextLink quiet href={HACKER_NEWS}>
                      Hacker News
                    </TextLink>
                    , and passed 100 stars in its first days.
                  </>
                ),
              },
            ]}
          />
        </div>
      </PageSection>

      <PageSection eyebrow="Timeline" title="Where ShellHub comes from" surface>
        <Timeline milestones={TIMELINE} />
      </PageSection>

      <PageSection eyebrow="Trusted in the field" title="ShellHub at work">
        <dl className="mt-12 grid grid-cols-2 gap-8 border-y border-border py-10 md:grid-cols-3">
          {STATS.map(([value, label, href]) => (
            <div key={label} className="flex flex-col-reverse">
              <dt className="mt-3 text-sm leading-relaxed text-text-secondary">
                {href ? (
                  <TextLink quiet href={href}>
                    {label}
                  </TextLink>
                ) : (
                  label
                )}
              </dt>
              <dd className="text-[clamp(2rem,4vw,2.75rem)] font-bold leading-none tracking-[-0.03em] text-text-primary">
                {value}
              </dd>
            </div>
          ))}
        </dl>
        <div className="mt-12 grid gap-6 md:grid-cols-2">
          {TESTIMONIALS.map((q) => (
            <figure
              key={q.name}
              className="flex flex-col rounded-xl border border-border bg-surface p-6"
            >
              <blockquote className="text-[15px] leading-relaxed text-text-primary">
                &ldquo;{q.quote}&rdquo;
              </blockquote>
              <figcaption className="mt-auto pt-5 text-sm text-text-secondary">
                <span className="font-semibold text-text-primary">
                  {q.name}
                </span>
                , {q.role} at{" "}
                {q.url ? (
                  <TextLink quiet href={q.url}>
                    {q.company}
                  </TextLink>
                ) : (
                  q.company
                )}
              </figcaption>
            </figure>
          ))}
        </div>
      </PageSection>

      <CTA contact={talkToSales("about")} />
    </SiteLayout>
  );
}

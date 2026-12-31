import { SiteLayout } from "@/components";
import { PageSection, RuledGrid } from "@/components/PageBlocks";
import { TextLink } from "@/components/TextLink";
import { useLocale } from "@/components/useLocale";
import { githubUrl, talkToSales } from "@/links";
import { CTA } from "@/views/landing/CTA";
import { PageHero } from "@/views/solutions/CasePage";
import { aboutCopy } from "./copy";
import { Timeline } from "./Timeline";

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
 * numbers and customer quotes from the field, the quotes in English as the customers wrote them.
 */
export default function About() {
  const locale = useLocale();
  const copy = aboutCopy(locale);
  return (
    <SiteLayout>
      <PageHero
        crumb={copy.crumb}
        title={copy.title}
        lead={copy.lead}
        cta={{
          primary: talkToSales("about", locale),
          secondary: { label: copy.code, href: githubUrl, external: true },
        }}
      />

      <PageSection
        eyebrow={copy.company.eyebrow}
        title={copy.company.title}
        surface
      >
        <div className="mt-12">
          <RuledGrid items={copy.company.items} />
        </div>
        <p className="mt-10 text-[15px] text-text-secondary">
          {copy.company.more}
        </p>
      </PageSection>

      <PageSection eyebrow={copy.story.eyebrow} title={copy.story.title}>
        <div className="mt-12">
          <RuledGrid items={copy.story.items} />
        </div>
      </PageSection>

      <PageSection
        eyebrow={copy.timeline.eyebrow}
        title={copy.timeline.title}
        surface
      >
        <Timeline milestones={copy.timeline.milestones} />
      </PageSection>

      <PageSection eyebrow={copy.work.eyebrow} title={copy.work.title}>
        <dl className="mt-12 grid grid-cols-2 gap-8 border-y border-border py-10 md:grid-cols-3">
          {copy.work.stats.map(([value, label, href]) => (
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
              <dd className="text-[clamp(2rem,4vw,2.75rem)] font-semibold leading-none tracking-[-0.01em] text-text-primary">
                {value}
              </dd>
            </div>
          ))}
        </dl>
        <div className="mt-12 grid gap-6 md:grid-cols-2">
          {TESTIMONIALS.map((q) => (
            <figure
              key={q.name}
              lang="en"
              className="flex flex-col rounded-xl border border-border bg-surface p-6"
            >
              <blockquote className="text-[15px] leading-relaxed text-text-primary">
                &ldquo;{q.quote}&rdquo;
              </blockquote>
              <figcaption
                lang={locale}
                className="mt-auto pt-5 text-sm text-text-secondary"
              >
                <span className="font-semibold text-text-primary">
                  {q.name}
                </span>
                , {q.role} {copy.work.at}{" "}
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

      <CTA contact={talkToSales("about", locale)} />
    </SiteLayout>
  );
}

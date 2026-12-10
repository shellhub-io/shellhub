import {
  ArrowRightIcon,
  ArrowUpRightIcon,
  GlobeAltIcon,
} from "@heroicons/react/24/outline";
import { SiteLayout } from "@/components";
import { CurrentPathProvider } from "@/components/CurrentPath";
import { LocaleProvider } from "@/components/Locale";
import { localeOfPath, withoutLocale } from "@/lib/locale";
import { PageTitle } from "@/components/PageTitle";
import { isExternal } from "@/links";

/** One document or page a legal section points to, with a line on what it holds. */
export interface LegalEntry {
  title: string;
  description: string;
  href: string;
}

/** A part of ShellHub, the sentence saying what governs it, and the documents that apply. */
export interface LegalSection {
  title: string;
  description: string;
  entries: LegalEntry[];
}

const DOMAIN = /\b((?:[a-z0-9-]+\.)*shellhub\.io)\b/;

function withDomainLinks(text: string) {
  return text.split(DOMAIN).map((part, i) =>
    i % 2 === 1 ? (
      <a
        key={part}
        href={`https://${part}`}
        target="_blank"
        rel="noopener noreferrer"
        className="text-primary hover:underline"
      >
        {part}
      </a>
    ) : (
      part
    ),
  );
}

/**
 * LegalIndex renders the legal hub at path: a link to the same hub in the other language, a title
 * and lead, one section per part of ShellHub with its documents as cards (an arrow pointing out
 * for one that leaves the site), any ShellHub domain in a section's description linked, and the
 * email for questions about the documents.
 */
export function LegalIndex({
  path,
  title,
  lead,
  alternate,
  sections,
  contact,
}: {
  path: string;
  title: string;
  lead: string;
  alternate: { label: string; href: string };
  sections: LegalSection[];
  contact: { label: string; email: string };
}) {
  return (
    <LocaleProvider value={localeOfPath(path)}>
      <CurrentPathProvider value={withoutLocale(path)}>
        <SiteLayout>
          <div className="mx-auto max-w-3xl px-4 pb-28 pt-36 sm:px-8">
            <div className="flex justify-center">
              <a
                href={alternate.href}
                className="inline-flex items-center gap-1.5 rounded-full border border-border px-3 py-1 text-xs text-text-secondary transition-colors hover:border-primary/50 hover:text-text-primary"
              >
                <GlobeAltIcon className="h-3.5 w-3.5" aria-hidden="true" />
                {alternate.label}
              </a>
            </div>
            <PageTitle className="mt-6 text-center">{title}</PageTitle>
            <p className="mx-auto mt-5 max-w-xl text-pretty text-center text-[17px] leading-relaxed text-text-secondary">
              {lead}
            </p>
            {sections.map((section) => (
              <section key={section.title} className="mt-16">
                <h2 className="text-xl font-semibold tracking-tight text-text-primary">
                  {section.title}
                </h2>
                <p className="mt-2 text-[15px] leading-relaxed text-text-secondary">
                  {withDomainLinks(section.description)}
                </p>
                <ul className="mt-5 space-y-3">
                  {section.entries.map((entry) => {
                    const external = isExternal(entry.href);
                    const Arrow = external ? ArrowUpRightIcon : ArrowRightIcon;
                    return (
                      <li key={entry.href}>
                        <a
                          href={entry.href}
                          {...(external
                            ? { target: "_blank", rel: "noopener noreferrer" }
                            : {})}
                          className="group flex items-center gap-6 rounded-xl border border-border bg-surface px-6 py-4 transition-colors hover:border-primary/50"
                        >
                          <span className="flex-1">
                            <span className="block font-semibold text-text-primary">
                              {entry.title}
                            </span>
                            <span className="mt-1 block text-sm leading-relaxed text-text-secondary">
                              {entry.description}
                            </span>
                          </span>
                          <Arrow
                            className="h-5 w-5 shrink-0 text-text-secondary transition-colors group-hover:text-primary"
                            aria-hidden="true"
                          />
                        </a>
                      </li>
                    );
                  })}
                </ul>
              </section>
            ))}
            <p className="mt-16 text-center text-sm text-text-secondary">
              {contact.label}{" "}
              <a
                href={`mailto:${contact.email}`}
                className="text-primary hover:underline"
              >
                {contact.email}
              </a>
            </p>
          </div>
        </SiteLayout>
      </CurrentPathProvider>
    </LocaleProvider>
  );
}

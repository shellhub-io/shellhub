import { SiteLayout } from "@/components";
import { CurrentPathProvider } from "@/components/CurrentPath";
import { PageGlow } from "@/components/Glow";
import { LocaleProvider } from "@/components/Locale";
import { NavAnchor } from "@/components/NavAnchor";
import { PageTitle } from "@/components/PageTitle";
import { baseLocale, type Locale } from "@/lib/locale";
import { docsUrl } from "@/links";
import { m } from "@/paraglide/messages";

const ways = (locale: Locale) => [
  { label: m.not_found_home({}, { locale }), href: "/" },
  { label: m.nav_product({}, { locale }), href: "/product" },
  { label: m.nav_use_cases({}, { locale }), href: "/use-cases" },
  { label: m.nav_docs({}, { locale }), href: docsUrl },
];

/**
 * NotFound renders the page Cloudflare Pages serves, with a 404, for a path the site does not have:
 * what happened and where to go instead, in locale. Pages serves the closest 404 page, so a
 * missing path under /pt-br gets the Portuguese one.
 */
export default function NotFound({ locale = baseLocale }: { locale?: Locale }) {
  return (
    <LocaleProvider value={locale}>
      <CurrentPathProvider value="/404">
        <SiteLayout>
          <section className="relative overflow-clip px-4 pb-32 pt-40 text-center sm:px-8">
            <PageGlow />
            <div className="relative">
              <p className="font-mono text-sm text-primary">404</p>
              <PageTitle className="mt-4">
                {m.not_found_title({}, { locale })}
              </PageTitle>
              <p className="mx-auto mt-5 max-w-md text-pretty text-[17px] leading-relaxed text-text-secondary">
                {m.not_found_body({}, { locale })}
              </p>
              <ul className="mt-10 flex flex-wrap justify-center gap-x-8 gap-y-3 text-[15px] font-medium">
                {ways(locale).map((w) => (
                  <li key={w.href}>
                    <NavAnchor
                      href={w.href}
                      className="text-primary hover:underline"
                    >
                      {w.label}
                    </NavAnchor>
                  </li>
                ))}
              </ul>
            </div>
          </section>
        </SiteLayout>
      </CurrentPathProvider>
    </LocaleProvider>
  );
}

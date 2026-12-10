import type { ReactNode } from "react";
import { SiteLayout } from "@/components";
import { CurrentPathProvider } from "@/components/CurrentPath";
import { LocaleProvider } from "@/components/Locale";
import { localeOfPath, withoutLocale } from "@/lib/locale";

/**
 * LegalPage frames a legal document rendered from Markdown, the terms, the privacy policy or the
 * DPA, in the site's header and footer and in the type those documents share. path is the page's
 * own address, so the navigation can mark it.
 */
export function LegalPage({
  path,
  children,
}: {
  path: string;
  children: ReactNode;
}) {
  return (
    <LocaleProvider value={localeOfPath(path)}>
      <CurrentPathProvider value={withoutLocale(path)}>
        <SiteLayout>
          <article
            className={[
              "mx-auto max-w-3xl px-4 pb-28 pt-36 text-[15px] leading-relaxed text-text-secondary sm:px-8",
              "[&_h1]:text-balance [&_h1]:text-[clamp(2.2rem,4.5vw,3.2rem)] [&_h1]:font-bold [&_h1]:leading-[1.05] [&_h1]:tracking-[-0.04em] [&_h1]:text-text-primary",
              "[&_h1+p]:mt-4 [&_h1+p]:text-sm",
              "[&_h2]:mt-14 [&_h2]:scroll-mt-24 [&_h2]:text-xl [&_h2]:font-semibold [&_h2]:tracking-tight [&_h2]:text-text-primary",
              "[&_h3]:mt-8 [&_h3]:font-semibold [&_h3]:text-text-primary",
              "[&_p]:mt-4 [&_ul]:mt-4 [&_ul]:list-disc [&_ul]:space-y-2 [&_ul]:pl-6",
              "[&_strong]:font-semibold [&_strong]:text-text-primary",
              "[&_a]:text-primary hover:[&_a]:underline",
              "[&_code]:font-mono [&_code]:text-[13px] [&_code]:text-text-primary",
              "[&_table]:mt-5 [&_table]:block [&_table]:w-full [&_table]:overflow-x-auto [&_table]:text-sm",
              "[&_th]:border-b [&_th]:border-border [&_th]:px-3 [&_th]:py-2 [&_th]:text-left [&_th]:font-semibold [&_th]:text-text-primary",
              "[&_td]:border-b [&_td]:border-border [&_td]:px-3 [&_td]:py-2 [&_td]:align-top",
            ].join(" ")}
          >
            {children}
          </article>
        </SiteLayout>
      </CurrentPathProvider>
    </LocaleProvider>
  );
}

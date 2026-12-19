import { cn } from "@shellhub/design-system/cn";
import { Footer } from "@shellhub/design-system/components";
import { LanguageSuggestion } from "@/components/LanguageSuggestion";
import { footerColumns, footerTagline } from "@/components/navData";
import { SiteHeader } from "@/components/SiteHeader";
import { StatusBadge } from "@/components/StatusBadge";
import { useLocale } from "@/components/useLocale";
import { localeFacts } from "@/lib/locale";
import { docsUrl, websiteUrl } from "@/links";
import { m } from "@/paraglide/messages";

/**
 * Page shell for every marketing route — full-height background, base type, and overflow-x
 * clipped so a decorative element that overhangs the viewport cannot scroll the page sideways.
 * className styles the shell and mainClassName the main element around children, so a page that
 * makes the shell a flex column can make main grow to fill it.
 */
export function SiteLayout({
  children,
  className,
  mainClassName,
}: {
  children: React.ReactNode;
  className?: string;
  mainClassName?: string;
}) {
  const locale = useLocale();
  return (
    <div
      className={cn(
        "min-h-screen overflow-x-clip bg-background font-sans text-text-primary antialiased",
        className,
      )}
    >
      <SiteHeader />
      <LanguageSuggestion />
      <main className={mainClassName}>{children}</main>
      <Footer
        websiteUrl={websiteUrl}
        docsUrl={docsUrl}
        columns={footerColumns(locale)}
        tagline={footerTagline(locale)}
        status={<StatusBadge />}
        rightsReserved={m.footer_rights({}, { locale })}
        homeHref={`${websiteUrl}${localeFacts[locale].prefix}`}
      />
    </div>
  );
}

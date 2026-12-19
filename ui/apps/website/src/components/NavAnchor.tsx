import type { AnchorHTMLAttributes, ReactNode } from "react";
import { useLocale } from "@/components/useLocale";
import { localeHref } from "@/lib/locale";
import { isExternal } from "@/links";

/**
 * NavAnchor renders a link that can leave the site: a navEntries link, in the desktop bar or the
 * mobile sheet, or a card on /help. An address off the site opens in a new tab, without handing it
 * the opener, and a path on the site stays in the same tab; isExternal decides which. href is
 * written for the English site, and a path that has a page in the language being rendered links
 * to that page instead. The header's call-to-action buttons are ActionButtons and
 * carry their own external flag.
 */
export function NavAnchor({
  href,
  children,
  ...props
}: AnchorHTMLAttributes<HTMLAnchorElement> & {
  href: string;
  children: ReactNode;
}) {
  const locale = useLocale();
  return (
    <a
      href={localeHref(href, locale)}
      {...(isExternal(href) && {
        target: "_blank",
        rel: "noopener noreferrer",
      })}
      {...props}
    >
      {children}
    </a>
  );
}

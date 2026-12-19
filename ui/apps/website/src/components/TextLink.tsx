import { cn } from "@shellhub/design-system/cn";
import type { ReactNode } from "react";
import { useLocale } from "@/components/useLocale";
import { localeHref } from "@/lib/locale";

/**
 * TextLink is a link inside a line of text, underlined so it reads as a link without the brand
 * colour. By default it is brighter than the text around it; quiet keeps the surrounding colour
 * and a faint underline, for a passage with many links where each one should not pull the eye,
 * and brightens only on hover. href is written for the English site and links to the page in the
 * language being rendered where one exists.
 */
export function TextLink({
  href,
  quiet = false,
  children,
}: {
  href: string;
  quiet?: boolean;
  children: ReactNode;
}) {
  const locale = useLocale();
  return (
    <a
      href={localeHref(href, locale)}
      className={cn(
        "underline underline-offset-4",
        quiet
          ? "decoration-border/70 transition-colors hover:text-text-primary hover:decoration-text-secondary"
          : "text-text-primary decoration-border hover:decoration-text-secondary",
      )}
    >
      {children}
    </a>
  );
}

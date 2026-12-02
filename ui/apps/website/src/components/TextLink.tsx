import type { ReactNode } from "react";

/**
 * TextLink is a link inside a line of text: brighter than the text around it and underlined, so
 * it reads as a link without the brand colour.
 */
export function TextLink({
  href,
  children,
}: {
  href: string;
  children: ReactNode;
}) {
  return (
    <a
      href={href}
      className="text-text-primary underline decoration-border underline-offset-4 hover:decoration-text-secondary"
    >
      {children}
    </a>
  );
}

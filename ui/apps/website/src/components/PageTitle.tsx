import { cn } from "@shellhub/design-system/cn";
import type { ReactNode } from "react";

/**
 * PageTitle is the h1 of a page that opens with a plain title rather than a PageHero, set in the
 * one size those pages share. className adds spacing or alignment.
 */
export function PageTitle({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <h1
      className={cn(
        "text-balance text-[clamp(2.4rem,5vw,3.6rem)] font-semibold leading-[1.05] tracking-[-0.01em]",
        className,
      )}
    >
      {children}
    </h1>
  );
}

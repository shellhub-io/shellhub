import { ArrowLeftIcon, ChevronRightIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { ReactNode } from "react";
import { Link } from "react-router-dom";
import { useFriendly } from "@/stores/interfaceStore";

/**
 * One crumb. An item with no to is the current page, and is rendered as text rather than a link.
 */
export interface BreadcrumbItem {
  label: ReactNode;
  to?: string;
  title?: string;
}

interface BreadcrumbProps {
  items: BreadcrumbItem[];
  className?: string;
}

/**
 * The breadcrumb trail, as a labelled nav landmark so it can be skipped. The friendly interface
 * shows only the way back to the nearest page above.
 */
export default function Breadcrumb({ items, className = "" }: BreadcrumbProps) {
  const friendly = useFriendly();
  const above = items
    .slice(0, -1)
    .filter((item) => item.to)
    .at(-1);

  if (friendly && above?.to)
    return (
      <nav aria-label="Breadcrumb" className={cn("mb-4 sm:pt-4", className)}>
        <Link
          to={above.to}
          className="-ml-1 inline-flex items-center gap-1.5 rounded-lg p-1 font-medium text-text-secondary hover:text-text-primary"
        >
          <ArrowLeftIcon className="h-4 w-4" strokeWidth={2} />
          {above.label}
        </Link>
      </nav>
    );

  return (
    <nav aria-label="Breadcrumb" className={cn("mb-5", className)}>
      <ol className="flex items-center gap-1.5 min-w-0">
        {items.map((item, i) => {
          const isLast = i === items.length - 1;
          const titleAttr =
            item.title ??
            (typeof item.label === "string" ? item.label : undefined);

          return (
            <li
              key={item.to ?? `leaf-${i}`}
              className="flex items-center gap-1.5 min-w-0"
            >
              {i > 0 && (
                <ChevronRightIcon
                  className="w-3 h-3 text-text-muted/40 shrink-0"
                  strokeWidth={2}
                  aria-hidden="true"
                />
              )}
              {item.to && !isLast ? (
                <Link
                  to={item.to}
                  title={titleAttr}
                  className="text-2xs font-mono text-text-muted hover:text-primary transition-colors truncate rounded-sm focus:outline-none focus-visible:ring-1 focus-visible:ring-primary/40 focus-visible:ring-offset-2 focus-visible:ring-offset-background"
                >
                  {item.label}
                </Link>
              ) : (
                <span
                  aria-current={isLast ? "page" : undefined}
                  title={titleAttr}
                  className="text-2xs font-mono text-text-secondary truncate"
                >
                  {item.label}
                </span>
              )}
            </li>
          );
        })}
      </ol>
    </nav>
  );
}

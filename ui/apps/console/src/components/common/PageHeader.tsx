import { ReactNode } from "react";
import { IconBadge } from "@shellhub/design-system/primitives";

interface PageHeaderProps {
  icon: ReactNode;
  overline?: string;
  title: string;
  description?: string;
  children?: ReactNode;
}

/**
 * The heading block every page opens with: icon, overline, title and actions. The overline names
 * where the page sits in the navigation; without one, the title stands alone.
 */
export default function PageHeader({
  icon,
  overline,
  title,
  description,
  children,
}: PageHeaderProps) {
  return (
    <div className="relative -mx-8 -mt-8 px-8 py-6 mb-8">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div className="flex items-start gap-4">
          <IconBadge size="lg">{icon}</IconBadge>
          <div>
            {overline && (
              <p className="text-2xs font-mono font-semibold uppercase tracking-label text-primary mb-1">
                {overline}
              </p>
            )}
            <h1 className="text-xl font-semibold text-text-primary leading-tight">
              {title}
            </h1>
            {description && (
              <p className="text-sm text-text-muted mt-1 max-w-xl">
                {description}
              </p>
            )}
          </div>
        </div>
        {children && <div className="shrink-0">{children}</div>}
      </div>
    </div>
  );
}

import type { ReactNode } from "react";

/**
 * A titled block of a friendly page, with an optional link or control across from the title.
 */
export default function Section({
  title,
  action,
  children,
}: {
  title: string;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="mt-10">
      <div className="mb-3 flex items-baseline justify-between gap-4">
        <h2 className="text-xl font-semibold text-text-primary">{title}</h2>
        {action}
      </div>
      {children}
    </section>
  );
}

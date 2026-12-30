import type { ReactNode } from "react";

/**
 * One thing known about a device, a container or a session, as a row of a definition list.
 */
export default function Fact({
  label,
  children,
}: {
  label: string;
  children: ReactNode;
}) {
  return (
    <div className="flex flex-col gap-0.5 py-3 sm:flex-row sm:gap-4">
      <dt className="w-44 shrink-0 text-text-secondary">{label}</dt>
      <dd className="min-w-0 flex-1 break-words text-text-primary">
        {children}
      </dd>
    </div>
  );
}

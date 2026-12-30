import type { ReactNode } from "react";
import { useFriendly } from "@/stores/interfaceStore";

interface ScreenIntroProps {
  eyebrow: string;
  title: string;
  lead?: ReactNode;
}

/**
 * The heading every screen outside the console opens with: the small mono eyebrow naming the
 * flow, the title and the line under it, so the sign-in screens, the guards and the first run
 * read as one family. The friendly interface centres it and leaves the eyebrow out.
 */
export default function ScreenIntro({
  eyebrow,
  title,
  lead,
}: ScreenIntroProps) {
  const friendly = useFriendly();

  if (friendly)
    return (
      <div className="friendly-intro mb-7 text-center">
        <h1 className="break-words text-3xl font-semibold leading-tight text-text-primary sm:text-4xl">
          {title}
        </h1>
        {lead && <p className="mt-2 text-lg text-text-secondary">{lead}</p>}
      </div>
    );

  return (
    <>
      <p className="text-2xs font-mono font-semibold uppercase tracking-wide text-primary mb-2">
        {eyebrow}
      </p>
      <h1 className="text-2xl font-bold tracking-tight text-text-primary mb-1.5">
        {title}
      </h1>
      {lead && <p className="text-sm text-text-secondary mb-8">{lead}</p>}
    </>
  );
}

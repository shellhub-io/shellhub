import { useEffect, useState } from "react";
import Face from "@/components/friendly/Face";

const LONGEST = 140;
const LEAST_MS = 3000;
const MS_PER_CHARACTER = 70;

/**
 * The friendly cloud, saying words in a balloon for as long as they take to read. Give each saying
 * its own key, so the same words said twice are said again. Long ones are cut.
 */
export default function TalkingCloud({ words }: { words?: string }) {
  const [quiet, setQuiet] = useState(false);
  const spoken =
    words && words.length > LONGEST ? `${words.slice(0, LONGEST)}…` : words;

  useEffect(() => {
    if (!spoken) return;
    const hush = setTimeout(
      () => setQuiet(true),
      LEAST_MS + spoken.length * MS_PER_CHARACTER,
    );
    return () => clearTimeout(hush);
  }, [spoken]);

  const talking = Boolean(spoken) && !quiet;

  return (
    <div className="flex min-h-14 items-center gap-5">
      <Face size={64} talking={talking} />
      <output className="block min-w-0">
        {talking && (
          <span className="friendly-tip relative block w-fit break-words px-4 py-2.5 font-semibold [overflow-wrap:anywhere]">
            <span
              aria-hidden="true"
              className="friendly-tip-tail left-0 top-1/2 -translate-x-1/3 -translate-y-1/2 rotate-45"
            />
            <span className="relative">{spoken}</span>
          </span>
        )}
      </output>
    </div>
  );
}

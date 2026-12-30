import { CheckCircleIcon, XCircleIcon } from "@heroicons/react/24/solid";

/**
 * How something went: on while it is going, done once it ended well, bad when it failed, and off for
 * a step that has no outcome.
 */
export type MarkState = "on" | "off" | "done" | "bad";

/**
 * The outcome drawn beside a sentence, a check, a cross or a dot, all the same width. Decorative: the
 * sentence says the same in words.
 */
export default function Mark({ state }: { state: MarkState }) {
  if (state === "done")
    return (
      <CheckCircleIcon className="size-[1.2rem] shrink-0 text-accent-green" />
    );
  if (state === "bad")
    return <XCircleIcon className="size-[1.2rem] shrink-0 text-accent-red" />;
  return <span className="friendly-dot" data-state={state} />;
}

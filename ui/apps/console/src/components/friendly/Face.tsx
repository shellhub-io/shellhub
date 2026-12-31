/**
 * How the face looks: awake, waiting for the user with its eyes up, or asleep.
 */
export type Mood = "ok" | "wait" | "sleep";

const INK = "#1b2740";
const CLOUD =
  "M15.4 36.4a10.4 10.4 0 1 1 3.55-20.18a10.1 10.1 0 0 1 20.1-.55a10.4 10.4 0 1 1 3.55 20.73z";
const PUPIL_Y: Record<Mood, number> = { ok: 22.4, wait: 20.6, sleep: 22.4 };
const MOUTH: Record<Mood, string> = {
  ok: "M25 29.4q4 3.6 8 0",
  wait: "M26 29.8q3 1.8 6 0",
  sleep: "M27.2 30.2q1.8 1.1 3.6 0",
};

/**
 * The face of the friendly interface, ShellHub's cloud with eyes. size is about its height, the
 * cloud being wider than that. Decorative: the sentence beside it says the same in words, so it is
 * hidden from screen readers.
 */
export default function Face({
  mood = "ok",
  size = 40,
}: {
  mood?: Mood;
  size?: number;
}) {
  return (
    <svg
      className="shrink-0"
      width={size * 1.25}
      height={(size * 1.25 * 36) / 54}
      viewBox="2 3.2 54 36"
      aria-hidden="true"
    >
      <path
        d={CLOUD}
        fill="#7f94ea"
        stroke="#c9d3fb"
        strokeWidth="5"
        strokeLinejoin="round"
        paintOrder="stroke"
      />
      {mood === "sleep" ? (
        <path
          d="M20.8 22.4q2.2 2.1 4.4 0M32.8 22.4q2.2 2.1 4.4 0"
          stroke={INK}
          strokeWidth="1.7"
          fill="none"
          strokeLinecap="round"
        />
      ) : (
        <g className="friendly-blink">
          <ellipse cx="23" cy="22.4" rx="3.6" ry="4.2" fill="#fff" />
          <ellipse cx="35" cy="22.4" rx="3.6" ry="4.2" fill="#fff" />
          <circle cx="23" cy={PUPIL_Y[mood]} r="1.9" fill={INK} />
          <circle cx="35" cy={PUPIL_Y[mood]} r="1.9" fill={INK} />
        </g>
      )}
      <path
        d={MOUTH[mood]}
        stroke={INK}
        strokeWidth="1.7"
        fill="none"
        strokeLinecap="round"
      />
    </svg>
  );
}

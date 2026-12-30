/**
 * How the face looks: awake, waiting for the user with its eyes up, or asleep.
 */
export type Mood = "ok" | "wait" | "sleep";

const INK = "#1b2740";
const PUPIL_Y: Record<Mood, number> = { ok: 21, wait: 18.8, sleep: 21 };
const MOUTH: Record<Mood, string> = {
  ok: "M15.5 30q4.5 4 9 0",
  wait: "M16.5 30.5q3.5 2 7 0",
  sleep: "M18 31q2 1.2 4 0",
};

/**
 * The face of the friendly interface. Decorative: the sentence beside it says the same in words,
 * so it is hidden from screen readers.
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
      width={(size * 40) / 46}
      height={size}
      viewBox="0 0 40 46"
      aria-hidden="true"
    >
      <rect x="1" y="1" width="38" height="44" rx="17" fill="#c9d3fb" />
      <rect x="4.5" y="4.5" width="31" height="37" rx="14" fill="#7f94ea" />
      {mood === "sleep" ? (
        <path
          d="M11.5 21q2.5 2.4 5 0M23.5 21q2.5 2.4 5 0"
          stroke={INK}
          strokeWidth="2"
          fill="none"
          strokeLinecap="round"
        />
      ) : (
        <g className="friendly-blink">
          <ellipse cx="14" cy="21" rx="4.1" ry="4.7" fill="#fff" />
          <ellipse cx="26" cy="21" rx="4.1" ry="4.7" fill="#fff" />
          <circle cx="14" cy={PUPIL_Y[mood]} r="2.1" fill={INK} />
          <circle cx="26" cy={PUPIL_Y[mood]} r="2.1" fill={INK} />
        </g>
      )}
      <path
        d={MOUTH[mood]}
        stroke={INK}
        strokeWidth="2"
        fill="none"
        strokeLinecap="round"
      />
    </svg>
  );
}

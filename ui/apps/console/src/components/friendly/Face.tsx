import { useEffect, useRef, useState, type MouseEvent } from "react";
import { gazeAt } from "./gaze";

/**
 * How the face looks: awake, waiting for the user with its eyes up, or asleep.
 */
export type Mood = "ok" | "wait" | "sleep";

const INK = "#1b2740";
const CLOUD =
  "M15.4 36.4a10.4 10.4 0 1 1 3.55-20.18a10.1 10.1 0 0 1 20.1-.55a10.4 10.4 0 1 1 3.55 20.73z";
const GLAD_MS = 900;
const HOP: Keyframe[] = [
  { transform: "none" },
  { transform: "translateY(4%) scale(1.08, 0.88)", offset: 0.18 },
  { transform: "translateY(-20%) scale(0.95, 1.07)", offset: 0.45 },
  { transform: "translateY(3%) scale(1.06, 0.92)", offset: 0.75 },
  { transform: "none" },
];
const EYE_Y = 22.4;
const PUPIL_Y: Record<Mood, number> = {
  ok: EYE_Y,
  wait: 20.6,
  sleep: EYE_Y,
};
const MOUTH: Record<Mood, string> = {
  ok: "M25 29.4q4 3.6 8 0",
  wait: "M26 29.8q3 1.8 6 0",
  sleep: "M27.2 30.2q1.8 1.1 3.6 0",
};

/**
 * The face of the friendly interface, ShellHub's cloud with eyes. size is about its height, the
 * cloud being wider than that. Its eyes follow a mouse that comes near, and a click makes it hop and
 * smile, awake or asleep. talking moves its mouth. Decorative: the sentence beside it says the same in words, so it is
 * hidden from screen readers.
 */
export default function Face({
  mood = "ok",
  size = 40,
  talking = false,
}: {
  mood?: Mood;
  size?: number;
  talking?: boolean;
}) {
  const pupils = useRef<SVGGElement>(null);
  const [pokes, setPokes] = useState(0);
  const [glad, setGlad] = useState(false);

  useEffect(() => {
    if (pokes === 0) return;
    const calm = setTimeout(() => setGlad(false), GLAD_MS);
    return () => clearTimeout(calm);
  }, [pokes]);

  const poke = ({ currentTarget }: MouseEvent<SVGSVGElement>) => {
    setPokes((count) => count + 1);
    setGlad(true);
    if (!window.matchMedia("(prefers-reduced-motion: reduce)").matches)
      currentTarget.animate(HOP, { duration: 520, easing: "ease-out" });
  };

  useEffect(() => {
    const follow = (event: PointerEvent) => {
      const eyes = pupils.current;
      const face = eyes?.ownerSVGElement?.getBoundingClientRect();
      if (!eyes || !face || event.pointerType !== "mouse") return;
      const gaze = gazeAt(
        event.clientX - (face.left + face.width / 2),
        event.clientY - (face.top + face.height / 2),
      );
      eyes.style.transform = gaze
        ? `translate(${gaze.x}px, ${gaze.y + EYE_Y - PUPIL_Y[mood]}px)`
        : "";
    };
    window.addEventListener("pointermove", follow, { passive: true });
    return () => window.removeEventListener("pointermove", follow);
  }, [mood]);

  return (
    <svg
      className="shrink-0"
      width={size * 1.25}
      height={(size * 1.25 * 36) / 54}
      viewBox="2 3.2 54 36"
      aria-hidden="true"
      onClick={poke}
    >
      <path
        d={CLOUD}
        fill="#7f94ea"
        stroke="#c9d3fb"
        strokeWidth="5"
        strokeLinejoin="round"
        paintOrder="stroke"
      />
      {glad ? (
        <path
          d="M20.4 23.6q2.6-3.8 5.2 0M32.4 23.6q2.6-3.8 5.2 0"
          stroke={INK}
          strokeWidth="1.9"
          fill="none"
          strokeLinecap="round"
        />
      ) : mood === "sleep" ? (
        <path
          d="M20.8 22.4q2.2 2.1 4.4 0M32.8 22.4q2.2 2.1 4.4 0"
          stroke={INK}
          strokeWidth="1.7"
          fill="none"
          strokeLinecap="round"
        />
      ) : (
        <g className="friendly-blink">
          <ellipse cx="23" cy={EYE_Y} rx="3.6" ry="4.2" fill="#fff" />
          <ellipse cx="35" cy={EYE_Y} rx="3.6" ry="4.2" fill="#fff" />
          <g ref={pupils} className="friendly-pupils">
            <circle cx="23" cy={PUPIL_Y[mood]} r="1.9" fill={INK} />
            <circle cx="35" cy={PUPIL_Y[mood]} r="1.9" fill={INK} />
          </g>
        </g>
      )}
      {glad ? (
        <path d="M25 28.4h8q-.4 4.6-4 4.6t-4-4.6z" fill={INK} />
      ) : talking ? (
        <ellipse
          className="friendly-talk"
          cx="29"
          cy="30.6"
          rx="2.7"
          ry="2.3"
          fill={INK}
        />
      ) : (
        <path
          d={MOUTH[mood]}
          stroke={INK}
          strokeWidth="1.7"
          fill="none"
          strokeLinecap="round"
        />
      )}
    </svg>
  );
}

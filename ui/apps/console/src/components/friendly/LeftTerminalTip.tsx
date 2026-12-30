import { cn } from "@shellhub/design-system/cn";
import { useRef } from "react";
import { createPortal } from "react-dom";
import { useLeftTerminalTipStore } from "@/stores/leftTerminalTipStore";

const GAP = 16;

const SIDE = {
  right: {
    balloon: "-translate-y-8",
    tail: "left-0 top-8 -translate-x-1/2 -translate-y-1/2 rotate-45",
  },
  above: {
    balloon: "-translate-x-full -translate-y-full",
    tail: "bottom-0 right-8 translate-y-1/2 -rotate-45",
  },
} as const;

/**
 * The balloon that tells a user who left a terminal that it stays open, pointing at whatever it is
 * rendered inside: the terminal's row, on its right, or the bottom bar's button, from above. It
 * leaves the page usable, and Got it puts it away for good in this browser.
 */
export default function LeftTerminalTip({
  name,
  side,
}: {
  name: string;
  side: keyof typeof SIDE;
}) {
  const learn = useLeftTerminalTipStore((s) => s.learn);
  const anchor = useRef<HTMLSpanElement>(null);

  const follow = (balloon: HTMLDivElement | null) => {
    if (!balloon) return;
    const place = () => {
      const target = anchor.current?.getBoundingClientRect();
      if (!target) return;
      const [left, top] =
        side === "right"
          ? [target.right + GAP, target.top + target.height / 2]
          : [target.right, target.top - GAP];
      balloon.style.left = `${left}px`;
      balloon.style.top = `${top}px`;
    };
    place();
    window.addEventListener("resize", place);
    window.addEventListener("scroll", place, true);
    return () => {
      window.removeEventListener("resize", place);
      window.removeEventListener("scroll", place, true);
    };
  };

  return (
    <>
      <span
        ref={anchor}
        aria-hidden="true"
        className="pointer-events-none absolute inset-0"
      />
      {createPortal(
        <div
          ref={follow}
          aria-live="polite"
          className={cn(
            "friendly-tip fixed z-30 w-72 max-w-[calc(100vw-2rem)] px-4 py-3",
            SIDE[side].balloon,
          )}
        >
          <span
            aria-hidden="true"
            className={cn("friendly-tip-tail", SIDE[side].tail)}
          />
          <p className="font-semibold">{name} is still open</p>
          <p className="mt-0.5 text-sm opacity-90">
            {side === "right"
              ? "Click it here to pick up where you left off, or the X to end it."
              : "Find it under More to pick up where you left off, or to end it."}
          </p>
          <button
            type="button"
            onClick={learn}
            className="friendly-tip-button mt-2.5 rounded-full px-3.5 py-1 text-sm font-semibold"
          >
            Got it
          </button>
        </div>,
        document.body,
      )}
    </>
  );
}

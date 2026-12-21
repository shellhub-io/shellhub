import { PauseIcon, PlayIcon } from "@heroicons/react/24/solid";
import { cn } from "@shellhub/design-system/cn";
import { useEffect, useRef, useState } from "react";
import { useLocale } from "@/components/useLocale";
import { useReducedMotion } from "@/lib/motion";
import { m } from "@/paraglide/messages";
import { sessionCast } from "./session-cast";

type Style = { color: number; bold: boolean };

type Cell = { ch: string; style: Style };

const PLAIN: Style = { color: 39, bold: false };
const HOLD_AT_END_MS = 2500;

const COLOR_CLASS: Record<number, string> = {
  30: "text-text-muted",
  31: "text-accent-red",
  32: "text-accent-green",
  33: "text-accent-yellow",
  34: "text-primary-light",
  35: "text-primary",
  36: "text-accent-cyan",
  37: "text-text-primary",
  39: "text-text-primary",
  90: "text-text-muted",
};

function applySgr(params: string, style: Style): Style {
  let next = { ...style };
  for (const p of (params || "0").split(";")) {
    const n = Number(p);
    if (n === 0) next = { ...PLAIN };
    else if (n === 1) next.bold = true;
    else if (n === 22) next.bold = false;
    else if ((n >= 30 && n <= 37) || n === 39 || (n >= 90 && n <= 97)) {
      next.color = n >= 90 ? n - 60 : n;
    }
  }
  return next;
}

function render(text: string): Cell[][] {
  const lines: Cell[][] = [[]];
  let row = 0;
  let col = 0;
  let style = PLAIN;
  let i = 0;
  while (i < text.length) {
    const ch = text[i];
    if (ch === "\u001b" && text[i + 1] === "[") {
      let j = i + 2;
      while (j < text.length && !/[a-zA-Z]/.test(text[j])) j += 1;
      if (text[j] === "m") style = applySgr(text.slice(i + 2, j), style);
      i = j + 1;
      continue;
    }
    if (ch === "\r") {
      col = 0;
    } else if (ch === "\n") {
      row += 1;
      lines[row] = [];
      col = 0;
    } else if (ch === "\b") {
      col = Math.max(0, col - 1);
    } else if (ch >= " ") {
      lines[row][col] = { ch, style };
      col += 1;
    }
    i += 1;
  }
  return lines;
}

const rendered = new Map<number, Cell[][]>();

function renderUpTo(count: number): Cell[][] {
  let lines = rendered.get(count);
  if (!lines) {
    lines = render(
      sessionCast.events
        .slice(0, count)
        .map(([, text]) => text)
        .join(""),
    );
    rendered.set(count, lines);
  }
  return lines;
}

function Line({ cells }: { cells: Cell[] }) {
  const runs: { text: string; style: Style }[] = [];
  for (const cell of cells) {
    const last = runs[runs.length - 1];
    if (
      last &&
      last.style.color === cell.style.color &&
      last.style.bold === cell.style.bold
    ) {
      last.text += cell.ch;
    } else {
      runs.push({ text: cell.ch, style: cell.style });
    }
  }
  return (
    <>
      {runs.map((r, i) => (
        <span
          // eslint-disable-next-line react/no-array-index-key -- a run is its position in the row, and two runs can share text and style
          key={i}
          className={cn(
            COLOR_CLASS[r.style.color],
            r.style.bold && "font-semibold",
          )}
        >
          {r.text}
        </span>
      ))}
    </>
  );
}

function clock(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  return `${String(Math.floor(s / 60)).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}`;
}

/**
 * The session recording card's player: the asciinema file of a real session, replayed at its own
 * pace in the site's type and colours, with a bar to pause, scrub and read the time. It loops,
 * pausing briefly on the last frame. Under prefers-reduced-motion it shows the last frame and
 * waits for a press of play.
 */
export function SessionReplay() {
  const locale = useLocale();
  const duration = sessionCast.events[sessionCast.events.length - 1][0];
  const still = useReducedMotion();
  const [elapsed, setElapsed] = useState(0);
  const [pressed, setPressed] = useState<boolean | null>(null);
  const playing = pressed ?? !still;
  const startedAt = useRef<number | null>(null);
  const offset = useRef(0);
  const screen = useRef<HTMLPreElement>(null);
  const box = useRef<HTMLDivElement>(null);
  const [onScreen, setOnScreen] = useState(false);
  const running = playing && onScreen;

  useEffect(() => {
    const el = box.current;
    if (!el || typeof IntersectionObserver !== "function") return;
    const watch = new IntersectionObserver(([entry]) =>
      setOnScreen(entry.isIntersecting),
    );
    watch.observe(el);
    return () => watch.disconnect();
  }, []);

  useEffect(() => {
    if (!running) return;
    let frame = 0;
    let holdUntil = 0;
    let last = offset.current;
    const tick = (now: number) => {
      if (startedAt.current === null) startedAt.current = now;
      let t = offset.current + (now - startedAt.current) / 1000;
      if (t >= duration) {
        if (holdUntil === 0) holdUntil = now + HOLD_AT_END_MS;
        if (now >= holdUntil) {
          startedAt.current = now;
          offset.current = 0;
          holdUntil = 0;
          t = 0;
        } else {
          t = duration;
        }
      } else {
        holdUntil = 0;
      }
      last = t;
      setElapsed(t);
      frame = requestAnimationFrame(tick);
    };
    frame = requestAnimationFrame(tick);
    return () => {
      cancelAnimationFrame(frame);
      offset.current = last;
      startedAt.current = null;
    };
  }, [running, duration]);

  const seek = (t: number) => {
    offset.current = t;
    startedAt.current = null;
    setElapsed(t);
    setPressed(playing);
  };

  const toggle = () => {
    if (playing) {
      offset.current = elapsed;
    } else if (elapsed >= duration) {
      offset.current = 0;
    }
    setPressed(!playing);
  };

  const at = pressed === null && still ? duration : elapsed;
  let count = 0;
  while (
    count < sessionCast.events.length &&
    sessionCast.events[count][0] <= at
  ) {
    count += 1;
  }
  const lines = renderUpTo(count);

  useEffect(() => {
    const el = screen.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [lines.length]);

  return (
    <div
      ref={box}
      className="overflow-hidden rounded-lg border border-primary/25 bg-primary/10"
    >
      <pre
        aria-live="off"
        ref={screen}
        className="m-0 h-[19rem] overflow-y-auto overflow-x-hidden whitespace-pre p-4 font-mono text-[11px] leading-[1.7] text-text-primary [scrollbar-color:rgb(var(--c-scrollbar))_transparent] [scrollbar-width:thin]"
      >
        {lines.map((cells, i) => (
          // eslint-disable-next-line react/no-array-index-key -- a terminal row is its position on the screen
          <div key={i} className="min-h-[1.7em]">
            <Line cells={cells} />
            {i === lines.length - 1 && (
              <span
                aria-hidden="true"
                className={cn(
                  "ml-px inline-block h-[1.1em] w-[0.6em] translate-y-[0.2em] bg-text-primary",
                  playing && "animate-pulse",
                )}
              />
            )}
          </div>
        ))}
      </pre>
      <div className="flex items-center gap-3 border-t border-primary/20 bg-primary/5 px-3 py-2 font-mono text-[11px] text-text-muted">
        <button
          type="button"
          onClick={toggle}
          aria-label={
            playing
              ? m.product_replay_pause({}, { locale })
              : m.product_replay_play({}, { locale })
          }
          className="grid h-6 w-6 shrink-0 place-items-center rounded-full bg-primary text-white"
        >
          {playing ? (
            <PauseIcon aria-hidden="true" className="h-3 w-3" />
          ) : (
            <PlayIcon aria-hidden="true" className="h-3 w-3" />
          )}
        </button>
        <span className="tabular-nums">
          {clock(at)} / {clock(duration)}
        </span>
        <input
          type="range"
          min={0}
          max={duration}
          step={0.1}
          value={at}
          onChange={(e) => seek(Number(e.target.value))}
          aria-label={m.product_replay_position({}, { locale })}
          className="h-1 flex-1 cursor-pointer accent-primary"
        />
        <span>1×</span>
      </div>
    </div>
  );
}

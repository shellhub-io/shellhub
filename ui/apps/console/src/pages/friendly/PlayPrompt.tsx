import {
  useEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
  type SubmitEvent,
} from "react";
import { DEFAULT_LOGIN } from "@/utils/sshid";
import type { pretendDevice } from "./pretendDevice";

const HOME = "/root";
const MOST_ENTRIES = 100;

interface Entry {
  id: number;
  cwd: string;
  command: string;
  output: string;
}

function Prompt({ device, cwd }: { device: string; cwd: string }) {
  return (
    <>
      <span className="text-[var(--cast-user)]">
        {DEFAULT_LOGIN}@{device}
      </span>
      :{cwd.replace(HOME, "~")}${" "}
    </>
  );
}

/**
 * A prompt to play with, under what children already show on the terminal. The device behind it is
 * pretend and loads with the first command, so whoever only looks downloads nothing. The arrows go through the commands typed, and clear and exit start over. The cursor is a
 * block that blinks, hollow while the prompt has no focus. onSay gets what
 * is written to /dev/cloud.
 */
export default function PlayPrompt({
  device,
  message,
  onSay,
  children,
}: {
  device: string;
  message: string;
  onSay?: (words: string) => void;
  children: ReactNode;
}) {
  const shell = useRef<Promise<ReturnType<typeof pretendDevice>>>(undefined);
  const input = useRef<HTMLInputElement>(null);
  const screen = useRef<HTMLDivElement>(null);
  const [entries, setEntries] = useState<Entry[]>([]);
  const [cwd, setCwd] = useState(HOME);
  const [line, setLine] = useState("");
  const [caret, setCaret] = useState(0);
  const [typed, setTyped] = useState<string[]>([]);
  const [back, setBack] = useState(0);
  const [cleared, setCleared] = useState(false);
  const [count, setCount] = useState(0);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (entries.length > 0 && screen.current)
      screen.current.scrollTop = screen.current.scrollHeight;
  }, [entries, busy]);

  const run = async (event: SubmitEvent) => {
    event.preventDefault();
    if (busy) return;
    const command = line.trim();
    setLine("");
    setCaret(0);
    setBack(0);
    if (command) setTyped([...typed, command]);
    if (command === "clear") {
      setEntries([]);
      setCleared(true);
      return;
    }
    if (command === "exit" || command === "logout") {
      shell.current = undefined;
      setEntries([]);
      setCwd(HOME);
      setCleared(false);
      return;
    }
    setEntries([
      ...entries.slice(1 - MOST_ENTRIES),
      { id: count, cwd, command, output: "" },
    ]);
    setCount(count + 1);
    if (!command) return;
    setBusy(true);
    shell.current ??= import("./pretendDevice").then((module) =>
      module.pretendDevice(device, message),
    );
    const answer = await shell.current
      .then((ready) => ready.run(command, cwd))
      .catch(() => {
        shell.current = undefined;
        return {
          output: "bash: could not start, try again",
          cwd,
          said: undefined,
        };
      });
    setEntries((all) =>
      all.map((entry) =>
        entry.id === count ? { ...entry, output: answer.output } : entry,
      ),
    );
    setCwd(answer.cwd);
    if (answer.said) onSay?.(answer.said);
    setBusy(false);
  };

  const recall = (event: KeyboardEvent) => {
    const step = { ArrowUp: 1, ArrowDown: -1 }[event.key];
    if (!step) return;
    event.preventDefault();
    const next = Math.min(typed.length, Math.max(0, back + step));
    setBack(next);
    const recalled = next === 0 ? "" : typed[typed.length - next];
    setLine(recalled);
    setCaret(recalled.length);
  };

  return (
    <div
      ref={screen}
      role="presentation"
      data-code
      onClick={() => {
        if (!window.getSelection()?.toString()) input.current?.focus();
      }}
      className="h-80 cursor-text overflow-y-auto px-4 pb-4 pt-1 font-mono text-[0.78rem] leading-relaxed"
    >
      {!cleared && children}
      <div aria-live="polite">
        {entries.map((entry) => (
          <div key={entry.id} className="whitespace-pre-wrap break-words">
            <Prompt device={device} cwd={entry.cwd} />
            {entry.command}
            {entry.output && <div>{entry.output}</div>}
          </div>
        ))}
      </div>
      <form onSubmit={(event) => void run(event)} className="flex">
        <span className="shrink-0 whitespace-pre">
          {!busy && <Prompt device={device} cwd={cwd} />}
        </span>
        <span className="relative min-w-0 flex-1">
          <span aria-hidden="true" className="whitespace-pre-wrap break-all">
            {line.slice(0, caret)}
            {!busy && (
              <span className="friendly-block-caret">{line[caret] ?? " "}</span>
            )}
            {line.slice(caret + 1)}
          </span>
          <input
            ref={input}
            value={line}
            onChange={(event) => {
              setLine(event.target.value);
              setCaret(
                event.target.selectionStart ?? event.target.value.length,
              );
            }}
            onSelect={(event) =>
              setCaret(event.currentTarget.selectionStart ?? line.length)
            }
            onKeyDown={recall}
            aria-label="Try a command on a pretend device"
            readOnly={busy}
            maxLength={500}
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            className="absolute inset-0 w-full bg-transparent text-transparent caret-transparent outline-none"
          />
        </span>
      </form>
    </div>
  );
}

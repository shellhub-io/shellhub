import { useEffect, useRef, useState } from "react";
import { SectionIntro } from "@/components/SectionIntro";
import { useLocale } from "@/components/useLocale";
import { prefersReducedMotion } from "@/lib/motion";
import { m } from "@/paraglide/messages";

type LineKind = "cmd" | "out" | "link" | "code" | "ask" | "prompt";

interface Line {
  kind: LineKind;
  text: string;
  answer?: string;
}

const LINES: Line[] = [
  { kind: "cmd", text: "ssh root@acme.pi-kitchen@cloud.shellhub.io" },
  { kind: "out", text: "" },
  { kind: "out", text: "  ShellHub doesn't know this SSH key yet." },
  { kind: "out", text: "" },
  { kind: "out", text: "  Open the link to add it to your identities:" },
  { kind: "out", text: "" },
  {
    kind: "link",
    text: "    https://cloud.shellhub.io/ssh-identities/new/K7QP2XMD",
  },
  { kind: "out", text: "" },
  { kind: "code", text: "  Security code:  K7QP 2XMD" },
  {
    kind: "code",
    text: "  Key:            SHA256:q3mJ8x0Vb1rTn9yW4kZ2cE7hLd5pA6sF0gU1iO8vXmQ",
  },
  { kind: "out", text: "" },
  {
    kind: "out",
    text: "  The console gives you a confirmation code once you add it.",
  },
  { kind: "out", text: "" },
  { kind: "ask", text: "Confirmation code: ", answer: "482 915" },
  { kind: "out", text: "" },
  { kind: "prompt", text: "root@pi-kitchen:~# " },
];

const STEPS: {
  title: typeof m.landing_try_install_title;
  body: typeof m.landing_try_install_title;
  code?: string;
}[] = [
  {
    title: m.landing_try_install_title,
    body: m.landing_try_install_body,
    code: "curl -sSf https://cloud.shellhub.io/install.sh | sh",
  },
  { title: m.landing_try_accept_title, body: m.landing_try_accept_body },
  {
    title: m.landing_try_ssh_title,
    body: m.landing_try_ssh_body,
    code: "ssh root@acme.pi-kitchen@cloud.shellhub.io",
  },
  { title: m.landing_try_key_title, body: m.landing_try_key_body },
];

const TYPE_MS = 38;

interface Progress {
  shown: number;
  typed: number;
}

const DONE: Progress = { shown: LINES.length, typed: 0 };

function TerminalLine({ line, typed }: { line: Line; typed?: number }) {
  const partial = (s: string) => (typed === undefined ? s : s.slice(0, typed));
  switch (line.kind) {
    case "cmd":
      return (
        <>
          <span className="text-accent-green">~ $ </span>
          <span className="text-text-primary">{partial(line.text)}</span>
        </>
      );
    case "ask":
      return (
        <>
          {line.text}
          <span className="text-text-primary">
            {typed === undefined
              ? line.answer
              : (line.answer ?? "").slice(0, typed)}
          </span>
        </>
      );
    case "link":
      return (
        <span className="text-primary underline underline-offset-2">
          {line.text}
        </span>
      );
    case "code":
      return <span className="text-text-primary">{line.text}</span>;
    case "prompt":
      return <span className="text-accent-green">{line.text}</span>;
    default:
      return <>{line.text}</>;
  }
}

/**
 * Landing section that walks through a first login: four steps from installing the agent to
 * approving a new key, next to a terminal that replays what the gateway prints for a key it has
 * not seen. The page is built with the finished transcript, so it reads without JavaScript; the
 * replay plays the first time the terminal scrolls into view and again from the replay button,
 * and with reduced motion the finished transcript stays.
 */
export function TryIt() {
  const locale = useLocale();
  const termRef = useRef<HTMLDivElement>(null);
  const [run, setRun] = useState(0);
  const [progress, setProgress] = useState<Progress>(DONE);

  useEffect(() => {
    const term = termRef.current;
    if (!term || prefersReducedMotion()) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          setRun((r) => (r === 0 ? 1 : r));
          observer.disconnect();
        }
      },
      { threshold: 0.3 },
    );
    observer.observe(term);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    if (run === 0) return;
    const timers: ReturnType<typeof setTimeout>[] = [];
    let cancelled = false;
    const sleep = (ms: number) =>
      new Promise<void>((resolve) => timers.push(setTimeout(resolve, ms)));

    const play = async () => {
      for (let i = 0; i < LINES.length; i++) {
        const line = LINES[i];
        if (line.kind === "ask") await sleep(1600);
        const typedText =
          line.kind === "cmd"
            ? line.text
            : line.kind === "ask"
              ? line.answer
              : undefined;
        if (typedText !== undefined) {
          for (let k = 0; k <= typedText.length; k++) {
            if (cancelled) return;
            setProgress({ shown: i, typed: k });
            await sleep(TYPE_MS);
          }
        }
        if (cancelled) return;
        setProgress({ shown: i + 1, typed: 0 });
        if (line.kind === "cmd") await sleep(450);
        else if (line.kind === "ask") await sleep(700);
        else await sleep(70);
      }
    };
    void play();

    return () => {
      cancelled = true;
      timers.forEach(clearTimeout);
    };
  }, [run]);

  const replay = () => {
    setProgress({ shown: 0, typed: 0 });
    setRun((r) => r + 1);
  };

  const typing = progress.shown < LINES.length ? LINES[progress.shown] : null;
  const typingVisible =
    typing && (typing.kind === "cmd" || typing.kind === "ask");

  return (
    <section className="border-t border-border bg-surface">
      <div className="mx-auto grid max-w-7xl items-center gap-12 px-4 py-24 sm:px-8 lg:grid-cols-[1fr_1.2fr] lg:gap-14">
        <div>
          <SectionIntro
            eyebrow={m.landing_try_eyebrow({}, { locale })}
            title={
              <>
                {m.landing_try_title_before({}, { locale })}{" "}
                <span className="text-primary">
                  {m.landing_try_title_accent({}, { locale })}
                </span>
              </>
            }
            lead={m.landing_try_lead({}, { locale })}
          />
          <ol className="mt-7 [counter-reset:step]">
            {STEPS.map((s) => (
              <li
                key={s.title({}, { locale: "en" })}
                className="grid grid-cols-[28px_minmax(0,1fr)] gap-3.5 border-t border-border py-3.5 [counter-increment:step]"
              >
                <span
                  aria-hidden="true"
                  className="pt-1 font-mono text-xs font-semibold text-primary before:content-[counter(step,decimal-leading-zero)]"
                />
                <div>
                  <h3 className="text-[15.5px] font-semibold">
                    {s.title({}, { locale })}
                  </h3>
                  <p className="mt-0.5 text-sm text-text-secondary">
                    {s.body({}, { locale })}
                  </p>
                  {s.code && (
                    <code className="mt-2 block overflow-x-auto whitespace-nowrap rounded-md border border-border bg-background px-2.5 py-2 font-mono text-[12.5px] text-text-primary">
                      <span
                        aria-hidden="true"
                        className="mr-2 select-none text-text-muted"
                      >
                        $
                      </span>
                      {s.code}
                    </code>
                  )}
                </div>
              </li>
            ))}
          </ol>
        </div>

        <div
          ref={termRef}
          className="overflow-hidden rounded-xl border border-border bg-background shadow-[0_30px_80px_-30px_theme(colors.primary.DEFAULT/35%)]"
        >
          <div className="flex items-center gap-1.5 border-b border-border bg-surface px-3.5 py-2.5">
            <i className="h-2.5 w-2.5 rounded-full bg-border-light" />
            <i className="h-2.5 w-2.5 rounded-full bg-border-light" />
            <i className="h-2.5 w-2.5 rounded-full bg-border-light" />
            <span
              data-markdown-skip
              className="ml-2.5 truncate font-mono text-xs text-text-muted"
            >
              {m.landing_try_terminal_title({}, { locale })}
            </span>
            <button
              type="button"
              onClick={replay}
              className="ml-auto rounded-md border border-border px-2 py-0.5 font-mono text-xs text-text-secondary hover:text-text-primary"
            >
              {m.landing_try_replay({}, { locale })}
            </button>
          </div>
          <pre
            aria-label={m.landing_try_terminal_label({}, { locale })}
            className="min-h-[260px] whitespace-pre-wrap break-all px-5 py-[18px] font-mono text-[13px] leading-[1.7] text-text-primary sm:min-h-[400px]"
          >
            {LINES.slice(0, progress.shown).map((line, i) => (
              // eslint-disable-next-line react/no-array-index-key -- the lines are a prefix of the constant LINES, so index i is always LINES[i]
              <span key={i}>
                <TerminalLine line={line} />
                {line.kind !== "prompt" && "\n"}
              </span>
            ))}
            {typingVisible && (
              <TerminalLine line={typing} typed={progress.typed} />
            )}
            <span className="inline-block h-[15px] w-2 animate-pulse bg-text-primary align-[-2px]" />
          </pre>
        </div>
      </div>
    </section>
  );
}

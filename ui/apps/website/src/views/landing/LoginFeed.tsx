import type { ComponentType, SVGProps } from "react";
import { Cog6ToothIcon, UserIcon } from "@heroicons/react/24/outline";
import IconClaudeCode from "~icons/simple-icons/claudecode";
import IconGemini from "~icons/simple-icons/googlegemini";
import IconOpenAi from "~icons/simple-icons/openai";
import { cn } from "@shellhub/design-system/cn";
import type { GlobeLogin } from "./globe/Globe";
import type { PrincipalKind, SessionKind } from "./globe/fleet";

const FADE = [0.9, 0.45, 0.15, 0];
const ROW_PX = 28;

const KIND_ICON: Record<
  PrincipalKind,
  ComponentType<SVGProps<SVGSVGElement>>
> = {
  person: UserIcon,
  claude: IconClaudeCode,
  openai: IconOpenAi,
  gemini: IconGemini,
  automation: Cog6ToothIcon,
};

const DID: Record<SessionKind, { done: string; tried: string }> = {
  shell: { done: "opened a shell on", tried: "tried to open a shell on" },
  exec: { done: "ran a command on", tried: "tried to run a command on" },
  sftp: { done: "copied files to", tried: "tried to copy files to" },
  "port forward": {
    done: "forwarded a port to",
    tried: "tried to forward a port to",
  },
};

function sentence(l: GlobeLogin): string {
  const who = l.noun ? `The ${l.who} ${l.noun}` : l.who;
  return l.refused
    ? `${who} ${DID[l.session].tried} ${l.hostname} and was refused`
    : `${who} ${DID[l.session].done} ${l.hostname}`;
}

/**
 * The latest logins the hero globe played, told as they reach its ShellHub mark: the newest
 * appears on the feed's bottom row, and each one before it is pushed up a row, fainter, until it
 * fades out. The feed keeps the height of three rows whether or not it holds any logins, so the
 * copy under it never moves. skip leaves that many rows empty under the logins, for a feed that
 * opens with earlier logins and keeps its brightest row for the next one. Each login is a
 * sentence: who, a person, an AI agent or one of the customer's automations, did what on which
 * device, or what it tried to do there before it was refused. Decoration only: it is hidden from
 * assistive technology and from the page's Markdown copy.
 */
export function LoginFeed({
  logins,
  skip = 0,
  className,
}: {
  logins: readonly (GlobeLogin & { id: number })[];
  skip?: number;
  className?: string;
}) {
  return (
    <ol
      aria-hidden="true"
      data-markdown-skip
      className={cn("pointer-events-none relative h-[78px] w-full", className)}
    >
      {logins.slice(0, FADE.length - skip).map((l, n) => {
        const i = n + skip;
        const Icon = KIND_ICON[l.kind];
        return (
          <li
            key={l.id}
            className="absolute inset-x-0 bottom-0 text-[12.5px] leading-[22px] transition-[transform,opacity] duration-700 ease-out"
            style={{
              opacity: FADE[i],
              transform: `translateY(${-i * ROW_PX}px)`,
            }}
          >
            <span className="flex animate-fade-in items-center justify-center gap-2.5">
              <Icon
                className={cn(
                  "h-3.5 w-3.5 shrink-0",
                  l.refused ? "text-accent-red" : "text-primary-light",
                )}
              />
              <span
                className={cn(
                  "truncate",
                  l.refused ? "text-accent-red/90" : "text-text-secondary",
                )}
              >
                {sentence(l)}
              </span>
            </span>
          </li>
        );
      })}
    </ol>
  );
}

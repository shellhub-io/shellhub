import { Cog6ToothIcon, UserIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import type { ComponentType, SVGProps } from "react";
import IconClaudeCode from "~icons/simple-icons/claudecode";
import IconGemini from "~icons/simple-icons/googlegemini";
import IconOpenAi from "~icons/simple-icons/openai";
import { useLocale } from "@/components/useLocale";
import type { Locale } from "@/lib/locale";
import { m } from "@/paraglide/messages";
import type { PrincipalKind, SessionKind } from "./globe/fleet";
import type { GlobeLogin } from "./globe/Globe";

const FADE = [1, 0.7, 0.4, 0];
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

const DID: Record<
  SessionKind,
  {
    done: typeof m.landing_feed_shell_done;
    tried: typeof m.landing_feed_shell_done;
  }
> = {
  shell: { done: m.landing_feed_shell_done, tried: m.landing_feed_shell_tried },
  exec: { done: m.landing_feed_exec_done, tried: m.landing_feed_exec_tried },
  sftp: { done: m.landing_feed_sftp_done, tried: m.landing_feed_sftp_tried },
  "port forward": {
    done: m.landing_feed_forward_done,
    tried: m.landing_feed_forward_tried,
  },
};

function sentence(l: GlobeLogin, locale: Locale): string {
  const who = l.noun
    ? m.landing_feed_automation({ name: l.who, noun: l.noun }, { locale })
    : l.who;
  const did = DID[l.session];
  return l.refused
    ? `${who} ${did.tried({}, { locale })} ${l.hostname} ${m.landing_feed_refused({}, { locale })}`
    : `${who} ${did.done({}, { locale })} ${l.hostname}`;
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
  const locale = useLocale();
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
            className="absolute inset-x-0 bottom-0 text-[13px] font-medium leading-[22px] transition-[transform,opacity] duration-700 ease-out"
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
                  l.refused ? "text-accent-red" : "text-text-primary",
                )}
              >
                {sentence(l, locale)}
              </span>
            </span>
          </li>
        );
      })}
    </ol>
  );
}

import {
  Cog6ToothIcon,
  SparklesIcon,
  UserIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import type { Session } from "@/client";
import { aiClientOf } from "./aiClients";
import Mark from "./Mark";
import { sessionOrigin, type SessionOrigin } from "./sessionOrigin";
import { sessionState } from "./words";

const ORIGIN: Record<
  SessionOrigin,
  { label: string; icon: typeof UserIcon; tone: string }
> = {
  person: {
    label: "A person",
    icon: UserIcon,
    tone: "bg-primary/10 text-primary",
  },
  ai: {
    label: "An AI agent",
    icon: SparklesIcon,
    tone: "bg-accent-yellow/10 text-accent-yellow",
  },
  automation: {
    label: "An automation",
    icon: Cog6ToothIcon,
    tone: "bg-accent-cyan/10 text-accent-cyan",
  },
};

/**
 * Who was behind a session, as an icon with how the session went on its corner. large is for the head
 * of the session's page, where the outcome is told beside it instead. A session that names nobody
 * keeps the outcome alone. A known AI client
 * shows its logo, and one we do not know the generic icon.
 */
export default function SessionAvatar({
  session,
  large = false,
}: {
  session: Session;
  large?: boolean;
}) {
  const origin = sessionOrigin(session);
  if (!origin) return large ? null : <Mark state={sessionState(session)} />;

  const { label, icon: Icon, tone } = ORIGIN[origin];
  const client = aiClientOf(session);
  const glyph = large ? "size-8" : "size-5";
  return (
    <span className="relative shrink-0" title={client?.name ?? label}>
      <span
        className={cn(
          "flex items-center justify-center",
          large ? "size-16 rounded-[20px]" : "size-10 rounded-full",
          client ? "bg-card text-text-primary" : tone,
        )}
      >
        {client ? (
          <svg
            viewBox="0 0 24 24"
            fill="currentColor"
            color={client.color}
            className={glyph}
            aria-hidden="true"
          >
            <path d={client.path} />
          </svg>
        ) : (
          <Icon className={glyph} />
        )}
      </span>
      <span className="sr-only">{label}</span>
      {!large && (
        <span className="absolute -bottom-1 -right-1 flex size-[1.2rem] items-center justify-center rounded-full bg-surface">
          <Mark state={sessionState(session)} />
        </span>
      )}
    </span>
  );
}

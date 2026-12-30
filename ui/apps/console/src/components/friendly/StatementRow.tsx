import type { ReactNode } from "react";
import { Link } from "react-router-dom";

const TARGET =
  "break-words text-left text-text-primary after:absolute after:inset-0 hover:underline";

interface StatementRowProps {
  state?: "on" | "off" | "wait" | "bad";
  mark?: ReactNode;
  title: ReactNode;
  to?: string;
  onOpen?: () => void;
  facts?: ReactNode[];
  warning?: ReactNode;
  actions?: ReactNode;
  below?: ReactNode;
  linkState?: unknown;
  children: ReactNode;
}

/**
 * How the friendly interface lists what reads better as a sentence than as columns: the title says
 * which one it is, children tell it as a sentence, and facts keep, a line each, what the sentence
 * leaves out. warning is for what stops it from working. mark replaces the dot that
 * state draws. The whole row leads to to or calls onOpen,
 * whichever is given, except where a fact or an action has a control of its own. linkState is the
 * router state to carries, and below is what an action opened under the row.
 */
export default function StatementRow({
  state,
  mark = <span className="friendly-dot" data-state={state} />,
  title,
  to,
  onOpen,
  facts = [],
  warning,
  actions,
  below,
  linkState,
  children,
}: StatementRowProps) {
  return (
    <li>
      <div className="relative flex flex-wrap items-center gap-3 py-4 sm:flex-nowrap">
        {mark}
        <div className="min-w-0 flex-1 max-sm:basis-[calc(100%-3.5rem)]">
          <p className="text-sm text-text-muted">{title}</p>
          {to ? (
            <Link to={to} state={linkState} className={`block ${TARGET}`}>
              {children}
            </Link>
          ) : onOpen ? (
            <button
              type="button"
              onClick={onOpen}
              className={`block ${TARGET}`}
            >
              {children}
            </button>
          ) : (
            <p className="break-words text-text-primary">{children}</p>
          )}
          {facts.map((fact, index) => (
            <div
              // eslint-disable-next-line react/no-array-index-key -- the facts of a row keep their places
              key={index}
              className="text-sm text-text-secondary [&_a]:relative [&_button]:relative"
            >
              {fact}
            </div>
          ))}
          {warning && <p className="text-sm text-accent-red">{warning}</p>}
        </div>
        {actions && (
          <div className="friendly-actions relative shrink-0 max-sm:w-full max-sm:pl-8">
            {actions}
          </div>
        )}
      </div>
      {below && <div className="pb-6 sm:pl-8">{below}</div>}
    </li>
  );
}

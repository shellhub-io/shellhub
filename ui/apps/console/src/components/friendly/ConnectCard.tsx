import { XMarkIcon } from "@heroicons/react/24/outline";
import { useId, type ReactNode } from "react";
import { Link } from "react-router-dom";
import CopyButton from "@/components/common/CopyButton";
import { useSshEndpoint } from "@/hooks/useSshEndpoint";
import type { ConnectProblem } from "@/stores/terminalStore";
import { useTerminalThemeStore } from "@/stores/terminalThemeStore";
import { DEFAULT_LOGIN, parseSshid, sshCommand, sshUrl } from "@/utils/sshid";
import { CAST, CAST_BUTTON, castStyle } from "./cast";
import RecMark from "./RecMark";

function TerminalPreview({
  prompt,
  system,
  recorded,
  onClose,
}: {
  prompt: string;
  system?: string;
  recorded: boolean;
  onClose: () => void;
}) {
  const { theme, fontFamilyWithFallback } = useTerminalThemeStore();

  return (
    <div
      style={{
        ...castStyle(theme.colors),
        fontFamily: fontFamilyWithFallback,
      }}
      className={`relative flex h-40 flex-col justify-end overflow-hidden rounded-[20px] p-5 ${CAST}`}
    >
      <div aria-hidden="true" data-code>
        {system && <p className="truncate text-sm opacity-60">{system}</p>}
        <p className="flex items-center text-lg">
          <span className="truncate text-[var(--cast-user)]">{prompt}</span>
          <span className="whitespace-pre">:~$ </span>
          <i className="friendly-caret shrink-0 !bg-[var(--cast-ink)]" />
        </p>
      </div>
      {recorded && (
        <span className="absolute left-4 top-4">
          <RecMark label="This session will be recorded" />
        </span>
      )}
      <button
        type="button"
        data-dismiss
        aria-label="Close"
        onClick={onClose}
        className={`absolute right-3 top-3 flex size-9 items-center justify-center rounded-full ${CAST_BUTTON}`}
      >
        <XMarkIcon className="size-5" />
      </button>
    </div>
  );
}

/**
 * The connect dialog of the friendly interface: the terminal about to open, drawn in the user's own
 * colours with a prompt that follows the login as it is typed, then the login with its button beside
 * it. logins are the ones that got in before, each of which connects at a click. problem is why the
 * last try did not get in. extra is what a legacy namespace asks to sign in with, and children what to
 * know before going in. titleId names the dialog.
 */
export default function ConnectCard({
  titleId,
  deviceName,
  system,
  recorded,
  sshid,
  login,
  logins,
  problem,
  canConnect,
  extra,
  onLogin,
  onPick,
  onClose,
  children,
}: {
  titleId: string;
  deviceName: string;
  system?: string;
  recorded: boolean;
  sshid: string;
  login: string;
  logins: string[];
  problem?: ConnectProblem;
  canConnect: boolean;
  extra?: ReactNode;
  onLogin: (login: string) => void;
  onPick: (login: string) => void;
  onClose: () => void;
  children: ReactNode;
}) {
  const loginId = useId();
  const endpoint = useSshEndpoint();
  const user = login.trim() || DEFAULT_LOGIN;
  const parts = parseSshid(sshid);
  const url = sshUrl(sshid, user);
  const others = logins.filter((known) => known !== login.trim());

  return (
    <div className="p-3">
      <TerminalPreview
        prompt={`${user}@${deviceName}`}
        system={system}
        recorded={recorded}
        onClose={onClose}
      />

      <div className="px-4 pb-4 pt-6 sm:px-5">
        <h2
          id={titleId}
          className="break-words text-2xl font-semibold leading-tight text-text-primary"
        >
          Connect to {deviceName}
        </h2>
        <label htmlFor={loginId} className="mt-1 block text-text-secondary">
          Which user of the device do you log in as?
        </label>

        {problem && (
          <div role="alert" className="mt-4">
            <p className="font-semibold text-accent-red">{problem.message}</p>
            {problem.hints.length > 0 && (
              <p className="text-sm text-text-secondary">
                {problem.hints.join(" ")}
              </p>
            )}
            {problem.links.map((link) => (
              <Link
                key={link.to}
                to={link.to}
                onClick={onClose}
                className="friendly-link mr-4 text-sm"
              >
                {link.label}
              </Link>
            ))}
          </div>
        )}

        <div className="friendly-ask mt-5">
          <input
            id={loginId}
            data-autofocus
            type="text"
            value={login}
            onChange={(event) => onLogin(event.target.value)}
            onFocus={(event) => event.target.select()}
            placeholder={DEFAULT_LOGIN}
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            className="min-w-0 flex-1 bg-transparent py-2 text-lg text-text-primary outline-none placeholder:text-text-muted"
          />
          <button
            type="submit"
            data-tone="go"
            className="friendly-button px-6"
            disabled={!canConnect}
          >
            Connect
          </button>
        </div>

        {!extra && others.length > 0 && (
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <span className="text-sm text-text-secondary">Or as</span>
            {others.map((known) => (
              <button
                key={known}
                type="button"
                className="friendly-chip"
                aria-label={`Connect as ${known}`}
                onClick={() => onPick(known)}
              >
                {known}
              </button>
            ))}
          </div>
        )}

        {extra && <div className="mt-5 space-y-5">{extra}</div>}

        <div className="mt-6 space-y-1 text-sm text-text-secondary">
          {children}
          {parts && url && (
            <p className="flex flex-wrap items-center gap-x-1.5">
              <a href={url} className="friendly-link">
                Open in my own terminal
              </a>
              or copy the command
              <CopyButton
                text={sshCommand(user, parts.namespace, parts.device, endpoint)}
              />
            </p>
          )}
        </div>
      </div>
    </div>
  );
}

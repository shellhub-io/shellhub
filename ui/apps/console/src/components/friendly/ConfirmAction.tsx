import { useState, type ReactNode } from "react";
import AskDialog from "./AskDialog";

/**
 * Asks before running a row's action, with children saying what it causes. action is what
 * useRowAction returns: it closes itself once the action works, and its error stays on the dialog
 * when it does not. Render it only while the action has a target.
 */
export default function ConfirmAction({
  title,
  label,
  tone,
  action,
  children,
}: {
  title: string;
  label: string;
  tone: "go" | "bad";
  action: {
    close: () => void;
    confirm: () => Promise<void> | void;
    error?: string | null;
  };
  children: ReactNode;
}) {
  const [busy, setBusy] = useState(false);

  return (
    <AskDialog
      title={title}
      onClose={action.close}
      actions={
        <>
          <button
            type="button"
            className="friendly-button"
            disabled={busy}
            onClick={action.close}
          >
            Not now
          </button>
          <button
            type="button"
            className="friendly-button"
            data-tone={tone}
            disabled={busy}
            onClick={() => {
              setBusy(true);
              void Promise.resolve(action.confirm()).finally(() =>
                setBusy(false),
              );
            }}
          >
            {label}
          </button>
        </>
      }
    >
      <p>{children}</p>
      {action.error && (
        <p role="alert" className="mt-3 text-sm text-accent-red">
          {action.error}
        </p>
      )}
    </AskDialog>
  );
}

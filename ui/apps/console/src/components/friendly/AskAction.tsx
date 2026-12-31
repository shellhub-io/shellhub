import { useState } from "react";
import type { EntityOperation } from "@/hooks/useActionDialog";
import AskDialog from "./AskDialog";

const QUESTION: Record<
  EntityOperation,
  {
    title: (name: string) => string;
    outcome: string;
    label: string;
    tone: "go" | "bad";
  }
> = {
  accept: {
    title: (name) => `Accept ${name}?`,
    outcome: "Your team will be able to access and manage it remotely.",
    label: "Accept",
    tone: "go",
  },
  reject: {
    title: (name) => `Reject ${name}?`,
    outcome: "Nobody will be able to reach it. You can still accept it later.",
    label: "Reject",
    tone: "go",
  },
  remove: {
    title: (name) => `Remove ${name}?`,
    outcome:
      "It leaves the namespace. While its agent keeps running, it can ask for approval again.",
    label: "Remove",
    tone: "bad",
  },
};

/**
 * Asks before accepting, rejecting or removing a device or container, in the friendly interface. The
 * buttons are held while onConfirm runs. disabled holds only the one that goes ahead, and problem
 * says why it cannot or why the last try failed.
 */
export default function AskAction({
  operation,
  name,
  problem,
  disabled,
  onConfirm,
  onClose,
}: {
  operation: EntityOperation;
  name: string;
  problem: string | null;
  disabled: boolean;
  onConfirm: () => Promise<void>;
  onClose: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const { title, outcome, label, tone } = QUESTION[operation];

  return (
    <AskDialog
      title={title(name)}
      onClose={onClose}
      actions={
        <>
          <button
            type="button"
            className="friendly-button"
            disabled={busy}
            onClick={onClose}
          >
            Not now
          </button>
          <button
            type="button"
            className="friendly-button"
            data-tone={tone}
            disabled={busy || disabled}
            onClick={() => {
              setBusy(true);
              void onConfirm().finally(() => setBusy(false));
            }}
          >
            {label}
          </button>
        </>
      }
    >
      <p>{outcome}</p>
      {problem && (
        <p role="alert" className="mt-3 text-sm text-accent-red">
          {problem}
        </p>
      )}
    </AskDialog>
  );
}

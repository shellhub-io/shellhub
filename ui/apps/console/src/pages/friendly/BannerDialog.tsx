import { useState, type SubmitEvent } from "react";
import type { Namespace } from "@/client";
import AskDialog from "@/components/friendly/AskDialog";
import { useEditNamespace } from "@/hooks/useNamespaceRequests";
import { BANNER_MAX_LENGTH } from "@/pages/settings/bannerSchema";
import { useTerminalLook } from "@/pages/settings/useTerminalLook";
import { formatCount } from "@/utils/count";

/**
 * Edits the text shown to anyone who connects to a device of the namespace, in the user's own
 * terminal colours. Saving it empty removes it.
 */
export default function BannerDialog({
  ns,
  onClose,
}: {
  ns: Namespace;
  onClose: () => void;
}) {
  const edit = useEditNamespace();
  const { style } = useTerminalLook();
  const current = ns.settings?.connection_announcement ?? "";
  const [text, setText] = useState(current);
  const [failed, setFailed] = useState(false);
  const tooLong = text.length > BANNER_MAX_LENGTH;
  const blocked = text === current || tooLong || edit.isPending;

  const save = async (event: SubmitEvent) => {
    event.preventDefault();
    if (blocked) return;
    setFailed(false);
    try {
      await edit.mutateAsync({
        path: { tenant: ns.tenant_id },
        body: { settings: { connection_announcement: text } },
      });
      onClose();
    } catch {
      setFailed(true);
    }
  };

  return (
    <AskDialog
      wide
      title="Welcome message"
      onClose={onClose}
      form={(event) => void save(event)}
      actions={
        <>
          <button
            type="button"
            className="friendly-button"
            disabled={edit.isPending}
            onClick={onClose}
          >
            Not now
          </button>
          <button
            type="submit"
            className="friendly-button"
            data-tone="go"
            disabled={blocked}
          >
            Save
          </button>
        </>
      }
    >
      <p>
        Everyone sees it when they connect to a device, such as a legal notice
        or who to call.
      </p>
      <textarea
        data-autofocus
        aria-label="Welcome message"
        value={text}
        onChange={(event) => setText(event.target.value)}
        rows={14}
        placeholder="Authorized use only."
        spellCheck={false}
        wrap="off"
        style={{ ...style, fontSize: 12 }}
        className="mt-4 block w-full resize-none rounded-xl p-4 leading-relaxed placeholder:opacity-50"
      />
      <p className="mt-1.5 text-sm text-text-muted">
        {tooLong
          ? `Too long: ${formatCount(text.length)} of ${formatCount(BANNER_MAX_LENGTH)} characters.`
          : "Leave it empty to show nothing."}
      </p>
      {failed && (
        <p role="alert" className="mt-3 text-sm text-accent-red">
          Could not save the message. Try again.
        </p>
      )}
    </AskDialog>
  );
}

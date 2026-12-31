import { cn } from "@shellhub/design-system/cn";
import { useState } from "react";
import type { Namespace } from "@/client";
import {
  CAST,
  CAST_BUTTON,
  CAST_CHIP,
  castStyle,
} from "@/components/friendly/cast";
import { useDevices } from "@/hooks/useDevices";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useSshEndpoint } from "@/hooks/useSshEndpoint";
import { useTerminalThemeStore } from "@/stores/terminalThemeStore";
import { DEFAULT_LOGIN, sshCommand } from "@/utils/sshid";
import BannerDialog from "./BannerDialog";
import PlayPrompt from "./PlayPrompt";

/**
 * A terminal, in the user's own colours, connecting to the device seen last, with the message the
 * namespace shows to everyone who connects. Whoever may change the message edits it from here. The
 * prompt under it can be played with: it answers from a pretend device, never from that
 * one, and onSay gets what it writes to /dev/cloud.
 */
export default function WelcomeTerminal({
  ns,
  onSay,
}: {
  ns: Namespace;
  onSay: (words: string) => void;
}) {
  const colors = useTerminalThemeStore((s) => s.theme.colors);
  const endpoint = useSshEndpoint();
  const { devices } = useDevices({ status: "accepted", perPage: 1 });
  const canEdit = useHasPermission("NamespaceUpdate");
  const [editing, setEditing] = useState(false);
  const message = ns.settings?.connection_announcement?.trim() ?? "";
  const device = devices[0]?.name ?? "device";

  return (
    <div
      style={castStyle(colors)}
      className={cn("overflow-hidden rounded-xl shadow-lg", CAST)}
    >
      <div className="flex min-h-12 items-center gap-2 px-4 py-2">
        <span
          className={cn(
            "whitespace-nowrap rounded-full px-2.5 py-0.5 text-xs",
            CAST_CHIP,
          )}
        >
          What people see
        </span>
        {canEdit && (
          <button
            type="button"
            className={cn(
              "ml-auto whitespace-nowrap rounded-lg px-3 py-1 text-sm font-semibold",
              CAST_BUTTON,
            )}
            onClick={() => setEditing(true)}
          >
            {message ? "Edit message" : "Add a message"}
          </button>
        )}
      </div>
      <PlayPrompt device={device} message={message} onSay={onSay}>
        <p className="whitespace-pre-wrap break-all">
          <span className="text-[var(--cast-user)]">$</span>{" "}
          {sshCommand(DEFAULT_LOGIN, ns.name, device, endpoint)}
        </p>
        {message && (
          <pre className="my-2 max-h-44 overflow-hidden [mask-image:linear-gradient(black_75%,transparent)]">
            {message}
          </pre>
        )}
      </PlayPrompt>
      {editing && <BannerDialog ns={ns} onClose={() => setEditing(false)} />}
    </div>
  );
}

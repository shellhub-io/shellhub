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

/**
 * A terminal, in the user's own colours, connecting to the device seen last, with the message the
 * namespace shows to everyone who connects. Whoever may change the message edits it from here. A
 * long one is cut to the terminal's height.
 */
export default function WelcomeTerminal({ ns }: { ns: Namespace }) {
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
      <pre className="px-4 pb-5 pt-1 font-mono text-[0.78rem] leading-relaxed">
        <span className="block whitespace-pre-wrap break-all">
          <span className="text-[var(--cast-user)]">$</span>{" "}
          {sshCommand(DEFAULT_LOGIN, ns.name, device, endpoint)}
        </span>
        {message && (
          <span className="my-2 block max-h-44 overflow-hidden [mask-image:linear-gradient(black_75%,transparent)]">
            {message}
          </span>
        )}
        <span className="block truncate">
          <span className="text-[var(--cast-user)]">
            {DEFAULT_LOGIN}@{device}
          </span>
          :~$ <span className="friendly-caret" />
        </span>
      </pre>
      {editing && <BannerDialog ns={ns} onClose={() => setEditing(false)} />}
    </div>
  );
}

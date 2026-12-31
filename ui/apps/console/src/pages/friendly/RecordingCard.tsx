import { PlayIcon } from "@heroicons/react/24/solid";
import { cn } from "@shellhub/design-system/cn";
import { Toggle } from "@shellhub/design-system/primitives";
import type { Namespace } from "@/client";
import { CAST, CAST_CHIP, castStyle } from "@/components/friendly/cast";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useEditNamespace } from "@/hooks/useNamespaceRequests";
import { useSettingSave } from "@/hooks/useSettingSave";
import { useTerminalThemeStore } from "@/stores/terminalThemeStore";

function Screen({ on }: { on: boolean }) {
  const colors = useTerminalThemeStore((s) => s.theme.colors);

  return (
    <div
      aria-hidden="true"
      style={castStyle(colors)}
      className={cn(
        "relative flex aspect-video w-full shrink-0 items-center justify-center rounded-xl sm:w-52",
        CAST,
        !on && "opacity-50",
      )}
    >
      <span
        className={cn(
          "absolute left-3 top-3 inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-xs font-semibold",
          CAST_CHIP,
        )}
      >
        <span className="friendly-rec" data-on={on || undefined} />
        REC
      </span>
      <span
        className={cn(
          "flex size-11 items-center justify-center rounded-full",
          CAST_CHIP,
        )}
      >
        <PlayIcon className="ml-0.5 size-5" />
      </span>
    </div>
  );
}

/**
 * Whether the namespace records its sessions, drawn as a player whose light is on while it does,
 * with the switch for whoever may change it.
 */
export default function RecordingCard({ ns }: { ns: Namespace }) {
  const edit = useEditNamespace();
  const canChange = useHasPermission("NamespaceEnableSessionRecord");
  const { error, run } = useSettingSave(
    "Could not change recording. Try again.",
  );
  const on = ns.settings?.session_record ?? false;

  return (
    <section
      aria-label="Recording"
      className="friendly-tile mt-10 !p-5 sm:!flex-row sm:items-center sm:!gap-6"
    >
      <Screen on={on} />
      <div className="min-w-0 flex-1">
        <h2 className="text-xl font-semibold text-text-primary">
          {on ? "Every session is being recorded" : "Record every session"}
        </h2>
        <p className="mt-1 text-pretty text-text-secondary">
          Watch any session again like a video, to find out what happened or to
          show someone how it was done.
        </p>
        {error && (
          <p role="alert" className="mt-2 text-sm text-accent-red">
            {error}
          </p>
        )}
      </div>
      <Toggle
        aria-label="Record every session"
        enabled={on}
        disabled={!canChange || edit.isPending}
        onChange={(session_record) =>
          void run(() =>
            edit.mutateAsync({
              path: { tenant: ns.tenant_id },
              body: { settings: { session_record } },
            }),
          )
        }
      />
    </section>
  );
}

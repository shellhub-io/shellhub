import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { CommandLineIcon } from "@heroicons/react/24/outline";
import { Button } from "@shellhub/design-system/primitives";
import {
  endWebSshSessionMutation,
  listWebSshSessionsOptions,
  type ListWebSshSessionsResponse,
} from "@/client";
import BaseDialog from "@/components/common/BaseDialog";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import { useCommandPaletteStore } from "@/stores/commandPaletteStore";
import { useTerminalStore } from "@/stores/terminalStore";
import { useAuthStore } from "@/stores/authStore";
import { useNamespaces } from "@/hooks/useNamespaceRequests";
import { useWorkspaceTabs } from "@/hooks/useWorkspaceTabs";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { generateRandomUUID } from "@/utils/random-uuid";
import { formatRelative } from "@/utils/date";

type KeptTerminal = ListWebSshSessionsResponse[number];

type Where = "here" | "elsewhere" | "detached";

function KeptTerminalRow({
  terminal,
  where,
  ending,
  onResume,
  onEnd,
}: {
  terminal: KeptTerminal;
  where: Where;
  ending: boolean;
  onResume: () => void;
  onEnd: () => void;
}) {
  const status = {
    here: "open in this tab",
    elsewhere: "attached elsewhere",
    detached: `detached ${formatRelative(terminal.detached_at ?? undefined)}`,
  }[where];

  return (
    <li
      aria-label={`${terminal.device_name} as ${terminal.username}`}
      className="flex items-center gap-3 px-4 py-2"
    >
      <div className="flex-1 min-w-0">
        <p className="text-sm font-medium text-text-primary truncate">
          {terminal.device_name}
        </p>
        <p className="text-2xs text-text-muted truncate">
          {terminal.username} · opened {formatRelative(terminal.opened_at)} ·{" "}
          {status}
        </p>
      </div>
      <Button size="sm" onClick={onResume}>
        {where === "here" ? "Show" : "Resume"}
      </Button>
      <Button size="sm" variant="ghost" disabled={ending} onClick={onEnd}>
        End
      </Button>
    </li>
  );
}

function Notice({
  role,
  children,
}: {
  role: "alert" | "status";
  children: string;
}) {
  return (
    <p role={role} className="px-4 py-8 text-center text-sm text-text-muted">
      {children}
    </p>
  );
}

function KeptTerminals() {
  const close = useCommandPaletteStore((s) => s.close);
  const activeTenant = useAuthStore((s) => s.tenant);
  const openHere = useTerminalStore((s) => s.sessions);
  const { namespaces } = useNamespaces();
  const workspace = useWorkspaceTabs();
  const [takeOver, setTakeOver] = useState<KeptTerminal | null>(null);
  const [unreachable, setUnreachable] = useState<string | null>(null);
  const { data: kept, isError } = useQuery(listWebSshSessionsOptions());
  const invalidate = useInvalidateByIds("listWebSshSessions");
  const end = useMutation({
    ...endWebSshSessionMutation(),
    onSettled: invalidate,
  });

  const namespaceName = (tenant: string) =>
    namespaces.find((ns) => ns.tenant_id === tenant)?.name ?? tenant;
  const inThisTab = (terminal: KeptTerminal) =>
    openHere.find((s) => s.sessionUid === terminal.session);

  async function resume(terminal: KeptTerminal) {
    setUnreachable(null);
    const local = inThisTab(terminal);
    if (local) {
      close();
      void workspace.showTerminal(local);
      return;
    }
    const id = generateRandomUUID();
    if (terminal.tenant_id !== activeTenant) {
      const entered = await workspace.openNamespace(
        terminal.tenant_id,
        namespaceName(terminal.tenant_id),
        { restoreSession: id },
      );
      if (!entered) {
        setUnreachable(namespaceName(terminal.tenant_id));
        return;
      }
    }
    useTerminalStore.getState().open(
      {
        deviceUid: terminal.device,
        deviceName: terminal.device_name,
        username: terminal.username,
        password: "",
        tenant: terminal.tenant_id,
        sessionUid: terminal.session,
      },
      id,
    );
    close();
  }

  if (isError)
    return <Notice role="alert">Could not load the terminals the server keeps.</Notice>;
  if (!kept)
    return <Notice role="status">Loading…</Notice>;
  if (kept.length === 0)
    return <Notice role="status">No terminal to resume</Notice>;

  const tenants = [...new Set(kept.map((t) => t.tenant_id))];

  return (
    <>
      {unreachable && (
        <p role="alert" className="px-4 pt-3 text-sm text-accent-red">
          Could not enter {unreachable} to resume the terminal.
        </p>
      )}
      {end.isError && (
        <p role="alert" className="px-4 pt-3 text-sm text-accent-red">
          Could not end the terminal. Try again.
        </p>
      )}
      <div className="max-h-96 overflow-y-auto py-1">
        {tenants.map((tenant) => (
          <div
            key={tenant}
            role="group"
            aria-label={namespaceName(tenant)}
            className="py-1"
          >
            <p className="px-4 pt-2 pb-1 text-2xs font-mono font-semibold uppercase tracking-label text-text-muted/50">
              {namespaceName(tenant)}
            </p>
            <ul>
              {kept
                .filter((t) => t.tenant_id === tenant)
                .map((terminal) => {
                  const where: Where = inThisTab(terminal)
                    ? "here"
                    : terminal.attached
                      ? "elsewhere"
                      : "detached";
                  return (
                    <KeptTerminalRow
                      key={terminal.session}
                      terminal={terminal}
                      where={where}
                      ending={
                        end.isPending &&
                        end.variables.body.session === terminal.session
                      }
                      onResume={() =>
                        where === "elsewhere"
                          ? setTakeOver(terminal)
                          : void resume(terminal)
                      }
                      onEnd={() =>
                        end.mutate({ body: { session: terminal.session } })
                      }
                    />
                  );
                })}
            </ul>
          </div>
        ))}
      </div>
      <ConfirmDialog
        open={takeOver !== null}
        onClose={() => setTakeOver(null)}
        onConfirm={async () => {
          if (takeOver) await resume(takeOver);
          setTakeOver(null);
        }}
        icon={<CommandLineIcon className="w-5 h-5" />}
        title="Take over this terminal?"
        description="Another browser is attached to it. It will be detached and told the terminal was opened somewhere else."
        confirmLabel="Take over"
        variant="warning"
      />
    </>
  );
}

/**
 * The Resume dialog, the "resume" view of the palette store: the terminals the server keeps for
 * the signed-in account, in every namespace, grouped by namespace. Resuming one opens it as a
 * terminal restored after a reload would be, entering its namespace first when it is not the
 * active one, and asks first when another browser is attached to it; one already open in this
 * tab is brought forward instead. Ending one ends its shell on the server.
 */
export default function ResumeTerminalsDialog() {
  const open = useCommandPaletteStore((s) => s.view === "resume");
  const close = useCommandPaletteStore((s) => s.close);

  if (!open) return null;

  return (
    <BaseDialog open onClose={close} size="md" aria-label="Resume a terminal">
      <div className="flex items-center gap-2.5 h-10 px-4 border-b border-border">
        <CommandLineIcon className="w-4 h-4 text-text-muted" aria-hidden />
        <h2 className="text-sm font-semibold text-text-primary">
          Resume a terminal
        </h2>
      </div>
      <KeptTerminals />
    </BaseDialog>
  );
}

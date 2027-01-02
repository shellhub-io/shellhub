import { CommandLineIcon } from "@heroicons/react/24/outline";
import { Button } from "@shellhub/design-system/primitives";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import {
  endWebSshSessionMutation,
  listWebSshSessionsOptions,
  type ListWebSshSessionsResponse,
} from "@/client";
import BaseDialog from "@/components/common/BaseDialog";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { useNamespaces } from "@/hooks/useNamespaceRequests";
import { useWorkspaceTabs } from "@/hooks/useWorkspaceTabs";
import { useAuthStore } from "@/stores/authStore";
import { useCommandPaletteStore } from "@/stores/commandPaletteStore";
import { useTerminalStore } from "@/stores/terminalStore";
import { formatRelative } from "@/utils/date";
import { generateRandomUUID } from "@/utils/random-uuid";

type KeptTerminal = ListWebSshSessionsResponse[number];

type Where = "here" | "elsewhere" | "detached";

function KeptTerminalRow({
  terminal,
  where,
  resuming,
  onResume,
}: {
  terminal: KeptTerminal;
  where: Where;
  resuming: boolean;
  onResume: () => void;
}) {
  const invalidate = useInvalidateByIds("listWebSshSessions");
  const end = useMutation({
    ...endWebSshSessionMutation(),
    onSettled: invalidate,
  });
  const place = terminal.container
    ? `${terminal.container.name} on ${terminal.device_name}`
    : `${terminal.device_name} as ${terminal.username}`;
  const status = {
    here: "open in this tab",
    elsewhere: "attached elsewhere",
    detached: `detached ${formatRelative(terminal.detached_at ?? undefined)}`,
  }[where];

  return (
    <li aria-label={place} className="flex items-center gap-3 px-4 py-2">
      <div className="flex-1 min-w-0">
        <p className="text-sm font-medium text-text-primary truncate">
          {terminal.container?.name ?? terminal.device_name}
        </p>
        <p className="text-2xs text-text-muted truncate">
          {terminal.container
            ? `container on ${terminal.device_name}`
            : terminal.username}{" "}
          · opened {formatRelative(terminal.opened_at)} · {status}
        </p>
        {end.isError && (
          <p role="alert" className="text-2xs text-accent-red">
            Could not end the terminal. Try again.
          </p>
        )}
      </div>
      <Button size="sm" disabled={resuming} onClick={onResume}>
        {where === "here" ? "Show" : "Resume"}
      </Button>
      <Button
        size="sm"
        variant="ghost"
        disabled={end.isPending}
        onClick={() => end.mutate({ body: { session: terminal.session } })}
      >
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
  const [resuming, setResuming] = useState<string | null>(null);
  const { data: kept, isError } = useQuery(listWebSshSessionsOptions());

  const namespaceName = (tenant: string) =>
    namespaces.find((ns) => ns.tenant_id === tenant)?.name ?? tenant;
  const inThisTab = (terminal: KeptTerminal) =>
    openHere.find(
      (s) =>
        s.sessionUid === terminal.session &&
        s.connectionStatus !== "disconnected",
    );

  async function resume(terminal: KeptTerminal) {
    setUnreachable(null);
    const local = inThisTab(terminal);
    if (local) {
      close();
      void workspace.showTerminal(local);
      return;
    }
    const ended = openHere.find((s) => s.sessionUid === terminal.session);
    if (ended) useTerminalStore.getState().close(ended.id);
    const id = generateRandomUUID();
    if (terminal.tenant_id !== activeTenant) {
      setResuming(terminal.session);
      const entered = await workspace
        .openNamespace(terminal.tenant_id, namespaceName(terminal.tenant_id), {
          restoreSession: id,
        })
        .finally(() => setResuming(null));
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
        container: terminal.container ?? undefined,
      },
      id,
    );
    close();
  }

  if (isError)
    return (
      <Notice role="alert">
        Could not load the terminals the server keeps.
      </Notice>
    );
  // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- an <output> is not reliably announced as a live region, so the status role stays
  if (!kept) return <Notice role="status">Loading…</Notice>;
  if (kept.length === 0)
    // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- an <output> is not reliably announced as a live region, so the status role stays
    return <Notice role="status">No terminal to resume</Notice>;

  const tenants = [...new Set(kept.map((t) => t.tenant_id))];

  return (
    <>
      {unreachable && (
        <p role="alert" className="px-4 pt-3 text-sm text-accent-red">
          Could not enter {unreachable} to resume the terminal.
        </p>
      )}
      <div className="max-h-96 overflow-y-auto py-1">
        {tenants.map((tenant) => (
          <div
            key={tenant}
            // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- this groups related content, not form controls, so a <fieldset> does not fit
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
                      resuming={resuming === terminal.session}
                      onResume={() =>
                        where === "elsewhere"
                          ? setTakeOver(terminal)
                          : void resume(terminal)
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
 * tab is brought forward instead, and one whose window in this tab ended replaces that window.
 * Ending one ends its shell on the server.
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

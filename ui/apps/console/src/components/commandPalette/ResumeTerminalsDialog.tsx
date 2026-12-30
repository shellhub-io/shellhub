import { CommandLineIcon } from "@heroicons/react/24/outline";
import { Button } from "@shellhub/design-system/primitives";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { endWebSshSessionMutation, listWebSshSessionsOptions } from "@/client";
import BaseDialog from "@/components/common/BaseDialog";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import {
  useResumeTerminal,
  type KeptTerminal,
} from "@/hooks/useResumeTerminal";
import { useCommandPaletteStore } from "@/stores/commandPaletteStore";
import { useFriendly } from "@/stores/interfaceStore";
import { formatRelative } from "@/utils/date";
import TakeOverDialog from "./TakeOverDialog";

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
  const { namespaceName, inThisTab, resume, resuming, unreachable } =
    useResumeTerminal();
  const [takeOver, setTakeOver] = useState<KeptTerminal | null>(null);
  const { data: kept, isError } = useQuery(listWebSshSessionsOptions());

  const show = async (terminal: KeptTerminal) => {
    if (await resume(terminal)) close();
  };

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
                          : void show(terminal)
                      }
                    />
                  );
                })}
            </ul>
          </div>
        ))}
      </div>
      <TakeOverDialog
        open={takeOver !== null}
        onClose={() => setTakeOver(null)}
        onConfirm={async () => {
          if (takeOver) await show(takeOver);
          setTakeOver(null);
        }}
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
 * Ending one ends its shell on the server. The friendly interface calls it Active terminals, the list its
 * sidebar and home start.
 */
export default function ResumeTerminalsDialog() {
  const open = useCommandPaletteStore((s) => s.view === "resume");
  const close = useCommandPaletteStore((s) => s.close);
  const title = useFriendly() ? "Active terminals" : "Resume a terminal";

  if (!open) return null;

  return (
    <BaseDialog open onClose={close} size="md" aria-label={title}>
      <div className="flex items-center gap-2.5 h-10 px-4 border-b border-border">
        <CommandLineIcon className="w-4 h-4 text-text-muted" aria-hidden />
        <h2 className="text-sm font-semibold text-text-primary">{title}</h2>
      </div>
      <KeptTerminals />
    </BaseDialog>
  );
}

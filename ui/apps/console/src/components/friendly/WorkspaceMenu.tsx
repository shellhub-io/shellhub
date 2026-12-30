import {
  CheckIcon,
  ChevronUpDownIcon,
  PlusIcon,
  ShieldCheckIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Dropdown } from "@shellhub/design-system/primitives";
import { useState, type ReactNode } from "react";
import AccountMenuItems from "@/components/layout/AccountMenuItems";
import SupportPaywallDialog from "@/components/layout/SupportPaywallDialog";
import { useCanEnterAdminConsole } from "@/hooks/useCanEnterAdminConsole";
import {
  useCurrentNamespace,
  useNamespaces,
} from "@/hooks/useNamespaceRequests";
import { useUserInfo } from "@/hooks/useUserRequests";
import { useWorkspaceTabs } from "@/hooks/useWorkspaceTabs";
import { accountDisplayName, useAuthStore } from "@/stores/authStore";
import { useCreateNamespaceStore } from "@/stores/createNamespaceStore";
import { canCreateNamespace } from "@/utils/namespaceCreation";
import { getInitials } from "@/utils/string";

function Row({
  current,
  onClick,
  children,
}: {
  current?: boolean;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-current={current || undefined}
      className={cn(
        "flex w-full items-center gap-2.5 rounded-md px-3 py-2 text-left text-sm hover:bg-hover-medium focus-visible:bg-hover-medium focus-visible:!shadow-none",
        current
          ? "font-semibold text-text-primary"
          : "text-text-secondary hover:text-text-primary",
      )}
    >
      {children}
    </button>
  );
}

/**
 * Where the user is and who they are, in one button at the foot of the friendly sidebar: the
 * namespace in use over the account. It opens the other namespaces, the creation of one where the
 * account may create it, the admin console for whoever may enter it, and the account's own
 * actions. onDone runs when one is taken, so a drawer hosting it can shut. When a namespace could
 * not be entered, it says why over the button.
 */
export default function WorkspaceMenu({ onDone }: { onDone: () => void }) {
  const person = useAuthStore(accountDisplayName);
  const { namespace } = useCurrentNamespace();
  const { namespaces } = useNamespaces();
  const { data: user } = useUserInfo();
  const workspace = useWorkspaceTabs();
  const canEnterAdmin = useCanEnterAdminConsole();
  const openCreate = useCreateNamespaceStore((s) => s.openDialog);
  const [open, setOpen] = useState(false);
  const [paywallOpen, setPaywallOpen] = useState(false);
  const failure = Object.values(workspace.failures).find(Boolean);
  const where = namespace?.name;

  const done = () => {
    setOpen(false);
    onDone();
  };
  const take = (action: () => void) => () => {
    done();
    action();
  };

  return (
    <>
      {failure && (
        <p role="alert" className="px-3 pb-1 text-sm text-accent-red">
          {failure}
        </p>
      )}
      <Dropdown
        mode="content"
        placement="top-start"
        portal
        open={open}
        onOpenChange={setOpen}
      >
        <Dropdown.Trigger>
          <button
            type="button"
            aria-label={
              where
                ? `Namespace ${where}, account ${person}`
                : `Account ${person}`
            }
            className="flex w-full items-center gap-3 rounded-xl bg-surface/45 p-2.5 text-left hover:bg-surface aria-expanded:bg-surface"
          >
            <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-primary/15 text-sm font-semibold text-primary">
              {getInitials(where ?? person)}
            </span>
            <span className="min-w-0 flex-1 leading-tight">
              <span className="block truncate font-semibold text-text-primary">
                {where ?? person}
              </span>
              {where && (
                <span className="block truncate text-sm text-text-secondary">
                  {person}
                </span>
              )}
            </span>
            <ChevronUpDownIcon className="h-5 w-5 shrink-0 text-text-muted" />
          </button>
        </Dropdown.Trigger>

        <Dropdown.Panel aria-label="Namespaces and account" className="w-64">
          {namespaces.length > 0 && (
            <div className="border-b border-border p-1.5">
              <p className="px-3 pb-1 pt-1.5 text-sm text-text-muted">
                Namespaces
              </p>
              <div className="max-h-56 overflow-y-auto">
                {namespaces.map((ns) => {
                  const current = ns.tenant_id === namespace?.tenant_id;
                  return (
                    <Row
                      key={ns.tenant_id}
                      current={current}
                      onClick={take(
                        () =>
                          void workspace.openNamespace(ns.tenant_id, ns.name),
                      )}
                    >
                      <span className="min-w-0 flex-1 truncate">{ns.name}</span>
                      {current && <CheckIcon className="h-4 w-4 shrink-0" />}
                    </Row>
                  );
                })}
              </div>
              {canCreateNamespace(user) && (
                <Row onClick={take(openCreate)}>
                  <PlusIcon className="h-4 w-4 shrink-0" />
                  Create namespace
                </Row>
              )}
            </div>
          )}
          {canEnterAdmin && (
            <div className="border-b border-border p-1.5">
              <Row onClick={take(() => void workspace.openAdmin())}>
                <ShieldCheckIcon className="h-4 w-4 shrink-0" />
                Admin console
              </Row>
            </div>
          )}
          <p className="truncate px-[1.1rem] pt-2.5 text-sm text-text-muted">
            {person}
          </p>
          <AccountMenuItems
            onDone={done}
            onHelpNeedsPlan={() => setPaywallOpen(true)}
          />
        </Dropdown.Panel>
      </Dropdown>
      <SupportPaywallDialog
        open={paywallOpen}
        onClose={() => setPaywallOpen(false)}
      />
    </>
  );
}

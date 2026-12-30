import type { ReactNode } from "react";
import { useNavigate } from "react-router-dom";
import type { Device } from "@/client";
import ActionDialog from "@/components/common/ActionDialog";
import Breadcrumb from "@/components/common/Breadcrumb";
import CopyButton from "@/components/common/CopyButton";
import DistroIcon from "@/components/common/DistroIcon";
import RenameSection, {
  type RenameSectionProps,
} from "@/components/common/RenameSection";
import RestrictedAction from "@/components/common/RestrictedAction";
import StatusDecisionActions from "@/components/common/StatusDecisionActions";
import TagsSection from "@/components/common/TagsSection";
import {
  useActionDialog,
  type EntityBase,
  type EntityOperation,
} from "@/hooks/useActionDialog";
import { useConnectFromLink } from "@/hooks/useConnectFromLink";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { useSshEndpoint } from "@/hooks/useSshEndpoint";
import { useTerminalStore } from "@/stores/terminalStore";
import { formatDateFull } from "@/utils/date";
import { normalizeDeviceTags } from "@/utils/deviceTags";
import { DEFAULT_LOGIN, sshCommand } from "@/utils/sshid";
import CommandLine from "./CommandLine";
import Fact from "./Fact";
import Section from "./Section";
import { presence } from "./words";

const STANDING = {
  pending: "Waiting for your approval",
  rejected: "Rejected",
} as const;

type TagChange = (options: {
  path: { uid: string; name: string };
}) => Promise<unknown>;

interface MachinePageProps {
  kind: "device" | "container";
  machine: Device;
  back: { to: string; label: string };
  rename: RenameSectionProps["rename"];
  addTag: TagChange;
  removeTag: TagChange;
  runAction: (
    entity: EntityBase,
    operation: EntityOperation,
    replace?: boolean,
  ) => Promise<void>;
  facts?: ReactNode;
  children?: ReactNode;
}

/**
 * A device's or a container's page: whether it is reachable, Connect, the ssh command that reaches
 * it, and what is known about it. A pending or rejected one offers the decision in place of
 * Connect. facts go into the list of what is known, and children beside the tags. Removing it
 * leads to back.
 */
export default function MachinePage({
  kind,
  machine,
  back,
  rename,
  addTag,
  removeTag,
  runAction,
  facts,
  children,
}: MachinePageProps) {
  const navigate = useNavigate();
  const { namespace } = useCurrentNamespace();
  const endpoint = useSshEndpoint();
  const connect = useTerminalStore((s) => s.connect);
  const canRename = useHasPermission("DeviceUpdate");
  const dialog = useActionDialog({
    onSuccess: (operation) => {
      if (operation === "remove") void navigate(back.to);
    },
  });

  useConnectFromLink(machine);

  const accepted = machine.status === "accepted";
  const standing =
    machine.status === "pending" || machine.status === "rejected"
      ? STANDING[machine.status]
      : presence(machine);
  const command =
    namespace &&
    sshCommand(DEFAULT_LOGIN, namespace.name, machine.name, endpoint);

  return (
    <div className="pb-8">
      <Breadcrumb items={[back, { label: machine.name }]} />

      <div className="flex flex-wrap items-center gap-4">
        <span className="flex h-16 w-16 shrink-0 items-center justify-center rounded-[20px] bg-card">
          <DistroIcon
            id={machine.info?.id ?? ""}
            className="text-4xl leading-none text-text-secondary"
          />
        </span>
        <div className="min-w-0 flex-1">
          <RenameSection
            uid={machine.uid}
            currentName={machine.name}
            rename={rename}
            entityLabel={kind}
            canRename={canRename}
          />
          <p className="mt-0.5 flex items-center gap-1.5 text-text-secondary">
            <span
              className="friendly-dot"
              data-state={!accepted ? "wait" : machine.online ? "on" : "off"}
            />
            {standing}
          </p>
        </div>
        <div className="flex gap-2">
          {accepted && (
            <RestrictedAction permission="DeviceConnect">
              <button
                type="button"
                className="friendly-button px-6"
                data-tone="go"
                disabled={!machine.online}
                onClick={() => connect(machine.uid, machine.name)}
              >
                Connect
              </button>
            </RestrictedAction>
          )}
          <StatusDecisionActions
            status={machine.status}
            onRequest={(operation) => dialog.requestAction(machine, operation)}
          />
        </div>
      </div>

      {accepted && command && (
        <Section title="From your own terminal">
          <CommandLine command={command} />
          <p className="mt-2 text-sm text-text-secondary">
            Change {DEFAULT_LOGIN} to the user you log in as on the {kind}.
          </p>
        </Section>
      )}

      <Section title={`About this ${kind}`}>
        <dl className="friendly-rows">
          <Fact label={kind === "container" ? "Image" : "System"}>
            {machine.info?.pretty_name ?? "Unknown"}
            {machine.info?.arch && `, ${machine.info.arch}`}
          </Fact>
          <Fact label="Agent version">
            {machine.info?.version || "Unknown"}
          </Fact>
          {machine.remote_addr && (
            <Fact label="Connects from">{machine.remote_addr}</Fact>
          )}
          {machine.identity?.mac && (
            <Fact label="MAC address">{machine.identity.mac}</Fact>
          )}
          <Fact label="Added">{formatDateFull(machine.created_at)}</Fact>
          {facts}
          <Fact label="ID">
            <span className="flex items-center gap-1">
              <code className="min-w-0 truncate font-mono text-sm">
                {machine.uid}
              </code>
              <CopyButton text={machine.uid} />
            </span>
          </Fact>
        </dl>
      </Section>

      <div className="mt-8 grid gap-3 sm:grid-cols-2">
        <div className="rounded-xl bg-card p-5">
          <TagsSection
            uid={machine.uid}
            tags={normalizeDeviceTags(machine).tags}
            addTag={addTag}
            removeTag={removeTag}
          />
        </div>
        {children}
      </div>

      {accepted && (
        <div className="mt-8">
          <RestrictedAction permission="DeviceRemove">
            <button
              type="button"
              className="font-medium text-text-muted hover:text-accent-red hover:underline"
              onClick={() => dialog.requestAction(machine, "remove")}
            >
              Remove this {kind}
            </button>
          </RestrictedAction>
        </div>
      )}

      {dialog.action && (
        <ActionDialog
          key={dialog.actionKey}
          action={dialog.action}
          onClose={dialog.close}
          onSuccess={dialog.handleSuccess}
          entityType={kind}
          runAction={runAction}
        />
      )}
    </div>
  );
}

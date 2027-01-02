import { CommandLineIcon } from "@heroicons/react/24/outline";
import { Button } from "@shellhub/design-system/primitives";
import type { ContainerHost } from "@/client";
import CopyButton from "@/components/common/CopyButton";
import Modal from "@/components/common/Modal";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { useSshEndpoint } from "@/hooks/useSshEndpoint";
import { dockerCommand } from "@/utils/sshid";

/**
 * The commands that reach a host's Docker from the person's own terminal.
 */
export default function HostCommands({
  host: { device_name: device },
  onClose,
}: {
  host: ContainerHost;
  onClose: () => void;
}) {
  const endpoint = useSshEndpoint();
  const { namespace } = useCurrentNamespace();
  const tenant = namespace?.name ?? "";
  const target = `${tenant}.${device}`;

  return (
    <Modal
      open
      onClose={onClose}
      icon={<CommandLineIcon />}
      title={`Connect to ${device}`}
      description="Run docker on this host from your own terminal."
      footer={
        <Button variant="ghost" onClick={onClose}>
          Close
        </Button>
      }
    >
      <dl className="space-y-4">
        {[
          {
            label: "With the ShellHub CLI",
            command: `shellhub docker ${target} ps`,
          },
          {
            label: "As a Docker context, for docker and the tools that use it",
            command: `shellhub docker ${target} --add-context`,
          },
          {
            label: "With docker alone",
            command: dockerCommand(tenant, device, endpoint),
          },
        ].map(({ label, command }) => (
          <div key={label}>
            <dt className="mb-1.5 text-xs text-text-secondary">{label}</dt>
            <dd className="flex items-center gap-2 rounded-lg border border-border bg-surface px-3 py-2">
              <code className="min-w-0 flex-1 break-all text-xs font-mono text-text-primary">
                {command}
              </code>
              <CopyButton text={command} />
            </dd>
          </div>
        ))}
      </dl>
    </Modal>
  );
}

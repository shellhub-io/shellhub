import {
  ChevronDoubleRightIcon,
  PlusIcon,
  ServerStackIcon,
} from "@heroicons/react/24/outline";
import { Button, DockerIcon } from "@shellhub/design-system/primitives";
import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import type { ContainerHost } from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import DataTable, { type Column } from "@/components/common/DataTable";
import EmptyCell from "@/components/common/EmptyCell";
import SearchField from "@/components/common/fields/SearchField";
import LastSeenCell from "@/components/common/LastSeenCell";
import OfflineLabel from "@/components/common/OfflineLabel";
import OnlineDot from "@/components/common/OnlineDot";
import PageHeader from "@/components/common/PageHeader";
import { useNavSectionTitle } from "@/components/layout/navSections";
import {
  CONTAINERS_REFRESH_MS,
  useContainerHosts,
} from "@/hooks/useContainerRequests";
import { formatBytes } from "@/utils/bytes";
import AddHostModal from "./AddHostModal";
import HostCommands from "./HostCommands";

/**
 * The hosts page: the namespace's devices with Docker. A row leads to its containers, and Connect, on one
 * a container policy opens to the person, shows the commands that reach it from their own terminal.
 */
export default function ContainerHosts() {
  const sectionTitle = useNavSectionTitle("/containers/hosts");
  const navigate = useNavigate();
  const [search, setSearch] = useState("");
  const [adding, setAdding] = useState(false);
  const [connecting, setConnecting] = useState<ContainerHost | null>(null);
  const { data, error, isLoading } = useContainerHosts({
    refetchInterval: CONTAINERS_REFRESH_MS,
  });
  const hosts = (data ?? []).filter((host) =>
    host.device_name.toLowerCase().includes(search.trim().toLowerCase()),
  );

  const columns: Column<ContainerHost>[] = [
    {
      key: "online",
      header: "",
      headerClassName: "w-12",
      render: (host) => <OnlineDot online={host.online} />,
    },
    {
      key: "name",
      header: "Hostname",
      render: (host) => (
        <span className="text-sm font-medium text-text-primary">
          {host.device_name}
        </span>
      ),
    },
    {
      key: "containers",
      header: "Containers",
      render: ({ device_uid: uid, running, total }) => (
        <Link
          to={`/containers?host=${uid}`}
          onClick={(e) => e.stopPropagation()}
          className="text-xs text-primary hover:underline whitespace-nowrap"
        >
          {total === 0 ? "None" : `${running} of ${total} running`}
        </Link>
      ),
    },
    {
      key: "engine",
      header: "Engine",
      render: ({ engine }) =>
        engine ? (
          <span
            className="flex items-center gap-1.5 text-xs text-text-secondary whitespace-nowrap"
            title={`Docker API ${engine.api_version}, ${engine.storage_driver}, ${engine.images} images`}
          >
            {engine.name === "Docker" && (
              <DockerIcon className="w-4 h-4 text-accent-blue" />
            )}
            {engine.name} {engine.version}
          </span>
        ) : (
          <EmptyCell />
        ),
    },
    {
      key: "os",
      header: "Operating System",
      render: ({ engine }) =>
        engine ? (
          <span
            className="block max-w-[180px] truncate text-xs text-text-secondary"
            title={`${engine.os}, kernel ${engine.kernel}, ${engine.arch}`}
          >
            {engine.os}
          </span>
        ) : (
          <EmptyCell />
        ),
    },
    {
      key: "resources",
      header: "Resources",
      render: ({ engine }) =>
        engine ? (
          <span className="text-xs text-text-secondary whitespace-nowrap">
            {engine.cpus} {engine.cpus === 1 ? "CPU" : "CPUs"},{" "}
            {formatBytes(engine.memory)}
          </span>
        ) : (
          <EmptyCell />
        ),
    },
    {
      key: "last_seen",
      header: "Last Seen",
      render: (host) => <LastSeenCell value={host.last_seen} />,
    },
    {
      key: "connect",
      header: "",
      headerClassName: "w-20",
      render: (host) => {
        if (!host.online) return <OfflineLabel />;
        if (!host.can_connect)
          return (
            <span
              className="text-xs text-text-muted whitespace-nowrap"
              title="No container policy lets you use this host's containers"
            >
              No access
            </span>
          );
        return (
          <Button
            variant="successSoft"
            size="sm"
            icon={
              <ChevronDoubleRightIcon className="w-3 h-3" strokeWidth={2} />
            }
            onClick={(e) => {
              e.stopPropagation();
              setConnecting(host);
            }}
          >
            Connect
          </Button>
        );
      },
    },
  ];

  return (
    <div>
      <PageHeader
        icon={<ServerStackIcon className="w-6 h-6" />}
        overline={sectionTitle}
        title="Hosts"
        description="The devices that run Docker"
      />
      <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
        <SearchField
          toolbar
          value={search}
          onChange={setSearch}
          placeholder="Search by hostname…"
          aria-label="Search hosts by hostname"
        />
        <Button
          size="sm"
          className="h-9"
          icon={<PlusIcon className="w-4 h-4" strokeWidth={2} />}
          onClick={() => setAdding(true)}
        >
          Add Host
        </Button>
      </div>
      <ApiErrorCallout error={error} />
      <DataTable
        label="Hosts"
        columns={columns}
        data={hosts}
        rowKey={(host) => host.device_uid}
        onRowClick={(host) =>
          void navigate(`/containers?host=${host.device_uid}`)
        }
        isLoading={isLoading}
        loadingMessage="Loading hosts..."
        itemLabel="host"
        emptyMessage={
          error
            ? "The hosts could not be read"
            : search
              ? "No host matches this search"
              : "No device here runs Docker"
        }
      />
      {adding && <AddHostModal onClose={() => setAdding(false)} />}
      {connecting && (
        <HostCommands host={connecting} onClose={() => setConnecting(null)} />
      )}
    </div>
  );
}

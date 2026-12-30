import type { ReactNode } from "react";
import type { SshIdentity } from "@/client";
import CopyButton from "@/components/common/CopyButton";
import DataTable, { type Column } from "@/components/common/DataTable";
import { formatDateFull, formatDateShort, formatRelative } from "@/utils/date";
import { shortFingerprint, sshIdentityEndOfLife } from "@/utils/sshIdentity";
import {
  IDENTITY_STATE,
  identityEnding,
  identityFailure,
  identityKey,
  identityOwner,
} from "./identityWords";

const NAME = "break-words text-left font-semibold text-text-primary";

/**
 * The SSH identities as sentences broken into columns: a row still reads left to right as who signs
 * in with which key, and a column compares the keys. onOpen answers what a row opens, or undefined
 * for a key the caller cannot edit, whose row is then plain text; actions draws what sits at its
 * end.
 */
export default function IdentityTable({
  identities,
  isCurrentBrowser,
  onOpen,
  actions,
}: {
  identities: SshIdentity[];
  isCurrentBrowser: (identity: SshIdentity) => boolean;
  onOpen: (identity: SshIdentity) => (() => void) | undefined;
  actions: (identity: SshIdentity) => ReactNode;
}) {
  const columns: Column<SshIdentity>[] = [
    {
      key: "who",
      header: "Who",
      render: (identity) => {
        const end = sshIdentityEndOfLife(identity);
        const open = onOpen(identity);
        const failure = identityFailure(end);
        return (
          <div className="flex items-center gap-3">
            <span
              className="friendly-dot"
              data-state={IDENTITY_STATE[end.tone]}
            />
            <div className="min-w-0">
              {open ? (
                <button
                  type="button"
                  onClick={open}
                  className={`${NAME} after:absolute after:inset-0 group-hover:underline`}
                >
                  <bdi>{identityOwner(identity)}</bdi>
                </button>
              ) : (
                <p className={NAME}>
                  <bdi>{identityOwner(identity)}</bdi>
                </p>
              )}
              <p className="break-words text-sm text-text-muted">
                <bdi>{identity.name}</bdi>
              </p>
              {failure && <p className="text-sm text-accent-red">{failure}</p>}
            </div>
          </div>
        );
      },
    },
    {
      key: "key",
      header: "Key",
      render: (identity) => (
        <>
          <p className="text-text-primary">
            <span className="text-text-secondary">signs in with</span>{" "}
            <b className="font-semibold">
              {identityKey(identity, isCurrentBrowser(identity))}
            </b>
          </p>
          <span className="relative inline-flex items-center gap-1 text-sm text-text-muted">
            <code title={identity.fingerprint}>
              {shortFingerprint(identity.fingerprint)}
            </code>
            <CopyButton text={identity.fingerprint} />
          </span>
        </>
      ),
    },
    {
      key: "used",
      header: "Last used",
      render: ({ last_used_at, created_at }) => (
        <>
          <p
            className="whitespace-nowrap text-text-primary"
            title={last_used_at ? formatDateFull(last_used_at) : undefined}
          >
            {last_used_at ? formatRelative(last_used_at) : "Never used"}
          </p>
          <p className="whitespace-nowrap text-sm text-text-muted">
            Added {formatDateShort(created_at)}
          </p>
        </>
      ),
    },
    {
      key: "ends",
      header: "Ends",
      render: (identity) => {
        const end = sshIdentityEndOfLife(identity);
        return (
          <span
            className="whitespace-nowrap text-text-secondary"
            title={end.title}
          >
            {identityEnding(end)}
          </span>
        );
      },
    },
    {
      key: "actions",
      header: "",
      render: (identity) => (
        <div className="friendly-actions relative flex justify-end">
          {actions(identity)}
        </div>
      ),
    },
  ];

  return (
    <DataTable
      label="SSH identities"
      columns={columns}
      data={identities}
      rowKey={(identity) => identity.id}
      rowClassName={(identity) =>
        onOpen(identity) ? "relative hover:bg-hover-subtle" : undefined
      }
    />
  );
}

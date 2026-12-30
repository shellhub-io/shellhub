import type { ReactNode } from "react";
import type { SshIdentity } from "@/client";
import CopyButton from "@/components/common/CopyButton";
import { formatDateShort } from "@/utils/date";
import { shortFingerprint, sshIdentityEndOfLife } from "@/utils/sshIdentity";
import {
  IDENTITY_STATE,
  identityEnding,
  identityFailure,
  identityKey,
  identityOwner,
} from "./identityWords";
import StatementRow from "./StatementRow";

/**
 * An SSH identity as a StatementRow: the key's name, whose it is and where it came from, its
 * fingerprint, and when it was added, last used and ends. A spent or expired key says that it no
 * longer works. The row calls onOpen, when there is one.
 */
export default function IdentityRow({
  identity,
  currentBrowser,
  onOpen,
  actions,
}: {
  identity: SshIdentity;
  currentBrowser: boolean;
  onOpen?: () => void;
  actions: ReactNode;
}) {
  const end = sshIdentityEndOfLife(identity);
  const lifetime = [
    `Added ${formatDateShort(identity.created_at)}`,
    identity.last_used_at
      ? `Last used ${formatDateShort(identity.last_used_at)}`
      : "Never used",
    identityEnding(end),
  ].filter(Boolean);

  return (
    <StatementRow
      state={IDENTITY_STATE[end.tone]}
      title={<bdi>{identity.name}</bdi>}
      onOpen={onOpen}
      facts={[
        lifetime.join(" · "),
        <span key="fingerprint" className="flex items-center gap-1">
          <code title={identity.fingerprint}>
            {shortFingerprint(identity.fingerprint)}
          </code>
          <CopyButton text={identity.fingerprint} />
        </span>,
      ]}
      warning={identityFailure(end)}
      actions={actions}
    >
      <b className="font-semibold">
        <bdi>{identityOwner(identity)}</bdi>
      </b>{" "}
      signs in with{" "}
      <b className="font-semibold">{identityKey(identity, currentBrowser)}</b>
    </StatementRow>
  );
}

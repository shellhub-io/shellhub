import {
  NoSymbolIcon,
  PauseIcon,
  PencilSquareIcon,
  PlayIcon,
} from "@heroicons/react/24/outline";
import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import type { ProvisioningKey } from "@/client";
import {
  getWaitingInfo,
  isInstallable,
  isSystemKey,
  provisioningKeyDisplayName,
  provisioningKeyLink,
} from "@/pages/provisioning-keys/helpers";
import { keyFacts, keyObstacle, keyWords } from "./keyWords";
import RowActions, { type RowAction } from "./RowActions";
import Section from "./Section";
import StatementRow from "./StatementRow";

interface KeyListProps {
  keys: ProvisioningKey[];
  openName: string | undefined;
  onOpen: (key: ProvisioningKey) => void;
  renderInstall: (key: ProvisioningKey) => ReactNode;
  onEdit: (key: ProvisioningKey) => void;
  onToggleDisabled: (key: ProvisioningKey) => void;
  onRevoke: (key: ProvisioningKey) => void;
}

function Waiting({ provisioningKey }: { provisioningKey: ProvisioningKey }) {
  const { waiting, beyondLimit } = getWaitingInfo(provisioningKey);
  return (
    <>
      <Link {...provisioningKeyLink(provisioningKey)} className="friendly-link">
        {waiting === 1
          ? "1 device waits for approval"
          : `${waiting} devices wait for approval`}
      </Link>
      {beyondLimit > 0 && `, ${beyondLimit} more than it can still take`}
    </>
  );
}

function KeyRow({
  provisioningKey: key,
  open,
  props,
}: {
  provisioningKey: ProvisioningKey;
  open: boolean;
  props: KeyListProps;
}) {
  const { before, strong, after } = keyWords(key);
  const obstacle = keyObstacle(key);
  const link = provisioningKeyLink(key);
  const permission = "ProvisioningKeyUpdate";
  const actions: RowAction[] = [];

  if (isInstallable(key))
    actions.push({
      label: open ? "Hide command" : "Get command",
      name: `of ${key.name}`,
      icon: null,
      main: true,
      onSelect: () => props.onOpen(key),
    });
  if (!isSystemKey(key) && !key.revoked)
    actions.push(
      {
        label: "Edit",
        name: key.name,
        icon: <PencilSquareIcon />,
        permission,
        onSelect: () => props.onEdit(key),
      },
      {
        label: key.disabled ? "Enable" : "Disable",
        name: key.name,
        icon: key.disabled ? <PlayIcon /> : <PauseIcon />,
        permission,
        onSelect: () => props.onToggleDisabled(key),
      },
      {
        label: "Revoke",
        name: key.name,
        icon: <NoSymbolIcon />,
        permission,
        danger: true,
        onSelect: () => props.onRevoke(key),
      },
    );

  return (
    <StatementRow
      state={obstacle ? "off" : "on"}
      title={provisioningKeyDisplayName(key)}
      to={link.to}
      linkState={link.state}
      facts={[
        keyFacts(key),
        ...(key.tags?.length ? [`Tagged ${key.tags.join(", ")}`] : []),
        ...(getWaitingInfo(key).waiting > 0
          ? [<Waiting key="waiting" provisioningKey={key} />]
          : []),
      ]}
      warning={obstacle}
      actions={actions.length > 0 && <RowActions actions={actions} />}
      below={open && props.renderInstall(key)}
    >
      {before} <b className="font-semibold">{strong}</b> {after}
    </StatementRow>
  );
}

/**
 * The provisioning keys as sentences saying which devices each lets in, the user's own first and
 * the built-in ones under a heading. The key named openName has renderInstall under it. A sentence
 * leads to the key's activity.
 */
export default function KeyList(props: KeyListProps) {
  const rows = (keys: ProvisioningKey[]) => (
    <ul className="friendly-rows">
      {keys.map((key) => (
        <KeyRow
          key={key.name}
          provisioningKey={key}
          open={key.name === props.openName}
          props={props}
        />
      ))}
    </ul>
  );
  const own = props.keys.filter((key) => !isSystemKey(key));
  const builtIn = props.keys.filter(isSystemKey);

  return (
    <>
      {own.length > 0 && rows(own)}
      {builtIn.length > 0 && (
        <Section title="Built in">{rows(builtIn)}</Section>
      )}
    </>
  );
}

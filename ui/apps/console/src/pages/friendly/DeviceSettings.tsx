import { LockClosedIcon } from "@heroicons/react/24/outline";
import { Toggle } from "@shellhub/design-system/primitives";
import type { ReactNode } from "react";
import type { Namespace } from "@/client";
import PageLoader from "@/components/common/PageLoader";
import AskDialog from "@/components/friendly/AskDialog";
import SettingsSection from "@/components/settings/SettingsSection";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { useSignatureEnforcement } from "@/pages/settings/useSignatureEnforcement";
import { formatCount } from "@/utils/count";

function Rule({
  icon,
  title,
  text,
  error,
  control,
}: {
  icon: ReactNode;
  title: string;
  text: ReactNode;
  error?: string;
  control: ReactNode;
}) {
  return (
    <li className="flex items-center gap-4 py-4">
      <span
        aria-hidden="true"
        className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/10 text-primary [&>svg]:size-5"
      >
        {icon}
      </span>
      <div className="min-w-0 flex-1">
        <p className="font-semibold text-text-primary">{title}</p>
        <div className="text-pretty text-sm text-text-secondary">{text}</div>
        {error && (
          <p role="alert" className="mt-1 text-sm text-accent-red">
            {error}
          </p>
        )}
      </div>
      {control}
    </li>
  );
}

function Signatures({ ns }: { ns: Namespace }) {
  const {
    enforced,
    unsigned,
    total,
    counted,
    disabled,
    error,
    confirming,
    change,
    confirm,
    cancel,
  } = useSignatureEnforcement(ns);
  const some = `${formatCount(unsigned)} of your ${formatCount(total)} devices`;

  return (
    <>
      <Rule
        icon={<LockClosedIcon />}
        title="Only devices that prove who they are"
        text={
          <>
            Refuse a device that cannot sign with its own key, so another one
            cannot pass for it.
            {!enforced && counted && unsigned > 0 && (
              <span className="block text-accent-yellow">
                {some} cannot do it yet. Update their agent first.
              </span>
            )}
          </>
        }
        error={error}
        control={
          <Toggle
            aria-label="Only devices that prove who they are"
            enabled={enforced}
            disabled={disabled}
            onChange={change}
          />
        }
      />
      {confirming && (
        <AskDialog
          title="Refuse the ones that cannot?"
          onClose={cancel}
          actions={
            <>
              <button
                type="button"
                className="friendly-button"
                onClick={cancel}
              >
                Not now
              </button>
              <button
                type="button"
                className="friendly-button"
                data-tone="bad"
                onClick={() => void confirm()}
              >
                Refuse them
              </button>
            </>
          }
        >
          <p>
            {counted
              ? `${some} will stop connecting`
              : "Devices that cannot sign will stop connecting"}{" "}
            until their agent is updated, and nobody will reach them in the
            meantime.
          </p>
        </AskDialog>
      )}
    </>
  );
}

/**
 * The settings about the namespace's devices themselves, not about who connects to them: whether
 * one has to sign with its own key to be let in. Turning it on asks first when that would cut some
 * off.
 */
export default function DeviceSettings() {
  const { namespace: ns } = useCurrentNamespace();

  if (!ns) return <PageLoader label="Loading settings" padding="lg" />;

  return (
    <SettingsSection
      title="Devices"
      description="What a device has to do to be part of this namespace."
    >
      <ul className="friendly-rows border-t border-border">
        <Signatures ns={ns} />
      </ul>
    </SettingsSection>
  );
}

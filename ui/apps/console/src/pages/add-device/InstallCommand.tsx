import {
  ArrowTopRightOnSquareIcon,
  BookOpenIcon,
  ChevronRightIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Button, Card, WindowChrome } from "@shellhub/design-system/primitives";
import { useState, type ReactNode } from "react";
import CopyButton from "@/components/common/CopyButton";
import InputField from "@/components/common/fields/InputField";
import NumericInput from "@/components/common/fields/NumericInput";
import CommandLine from "@/components/friendly/CommandLine";
import { METHODS, type Method } from "@/pages/install/methods";
import { useFriendly } from "@/stores/interfaceStore";
import {
  buildAgentInstallCommand,
  noProxyError,
  proxyUrlError,
} from "./agentInstallCommand";

const OPTIONAL = (
  <span className="text-text-muted/50 normal-case tracking-normal text-2xs">
    (optional)
  </span>
);

/**
 * The install command for a method, with the credential the caller puts on it, the agent's
 * optional flags under Advanced options, and a note on what happens once it runs, when given. options opens the advanced
 * ones, and stays in sight for a manual method, which has no others. A manual method
 * gets its platform guide instead, since the installer does not run it.
 */
export default function InstallCommand({
  method,
  credential,
  outcome,
  options,
}: {
  method: Method;
  credential?: { name: string; value: string };
  outcome?: ReactNode;
  options?: ReactNode;
}) {
  const friendly = useFriendly();
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [hostname, setHostname] = useState("");
  const [identity, setIdentity] = useState("");
  const [keepaliveInterval, setKeepaliveInterval] = useState("");
  const keepaliveIntervalError =
    keepaliveInterval && parseInt(keepaliveInterval, 10) < 1
      ? "Interval must be a positive number"
      : "";
  const [proxy, setProxy] = useState("");
  const [noProxy, setNoProxy] = useState("");
  const proxyError = proxyUrlError(proxy);
  const noProxyListError = noProxyError(noProxy);

  const info = METHODS.find((m) => m.id === method)!;

  if (info.manual) {
    return (
      <div className="space-y-4">
        {options}
        <Card className="p-5">
          <div className="flex items-start gap-3">
            <div className="w-9 h-9 rounded-lg bg-accent-yellow/10 border border-accent-yellow/20 flex items-center justify-center shrink-0">
              <BookOpenIcon className="w-4.5 h-4.5 text-accent-yellow" />
            </div>
            <div>
              <p className="text-sm text-text-primary font-medium mb-1">
                Manual installation required
              </p>
              <p className="text-2xs text-text-muted leading-relaxed mb-3">
                {info.label} is set up with the platform&apos;s own toolchain.
                The guide walks through it.
              </p>
              <Button
                variant="warningSoft"
                as="a"
                size="sm"
                href={info.docsUrl}
                target="_blank"
                rel="noopener noreferrer"
                iconRight={
                  <ArrowTopRightOnSquareIcon
                    className="w-3 h-3"
                    strokeWidth={2}
                  />
                }
              >
                View {info.label} guide
              </Button>
            </div>
          </div>
        </Card>
      </div>
    );
  }

  const command = buildAgentInstallCommand({
    origin: window.location.origin,
    method,
    credential,
    hostname,
    identity,
    keepaliveInterval:
      keepaliveInterval.trim() && !keepaliveIntervalError
        ? parseInt(keepaliveInterval, 10)
        : undefined,
    proxy: proxyError ? undefined : proxy,
    noProxy: noProxyListError ? undefined : noProxy,
  });

  return (
    <div className="space-y-3">
      {friendly ? (
        <CommandLine command={command} terminal />
      ) : (
        <WindowChrome titleBarSlot={<CopyButton text={command} showLabel />}>
          <pre className="text-accent-cyan whitespace-pre-wrap break-all">
            <span className="text-text-muted select-none">$ </span>
            {command}
          </pre>
        </WindowChrome>
      )}

      <button
        type="button"
        onClick={() => setShowAdvanced(!showAdvanced)}
        aria-expanded={showAdvanced}
        className="flex items-center gap-1.5 text-2xs font-mono text-text-muted hover:text-text-secondary transition-colors"
      >
        <ChevronRightIcon
          className={cn(
            "w-3 h-3 transition-transform",
            showAdvanced && "rotate-90",
          )}
          strokeWidth={2}
        />
        {friendly ? "Options" : "Advanced options"}
      </button>

      {showAdvanced && (
        <Card className="p-4 space-y-4 animate-fade-in">
          {options}
          <InputField
            id="add-device-hostname"
            label="Preferred Hostname"
            labelAdornment={OPTIONAL}
            value={hostname}
            onChange={setHostname}
            placeholder="my-device"
            hint="Override the device hostname reported to ShellHub."
          />
          <InputField
            id="add-device-identity"
            label="Preferred Identity"
            labelAdornment={OPTIONAL}
            value={identity}
            onChange={setIdentity}
            placeholder="server-01"
            hint="Set a custom identity string for the device."
          />
          <NumericInput
            id="add-device-keepalive"
            label="Keep Alive Interval"
            labelAdornment={OPTIONAL}
            value={keepaliveInterval}
            onChange={setKeepaliveInterval}
            placeholder="30"
            hint="Interval in seconds between keep-alive messages sent by the agent. Defaults to 30."
            error={keepaliveIntervalError || undefined}
          />
          <InputField
            id="add-device-proxy"
            label="Proxy URL"
            labelAdornment={OPTIONAL}
            value={proxy}
            onChange={setProxy}
            placeholder="http://proxy.example.com:3128"
            hint="For a device that reaches the internet only through a proxy. Use http://, https://, socks5:// or socks5h://, with user:password@ when the proxy asks for credentials."
            error={proxyError || undefined}
          />
          <InputField
            id="add-device-no-proxy"
            label="No proxy for"
            labelAdornment={OPTIONAL}
            value={noProxy}
            onChange={setNoProxy}
            placeholder="localhost,.internal,10.0.0.0/8"
            hint="Comma-separated hosts, domains and CIDRs the device reaches directly."
            error={noProxyListError || undefined}
          />
        </Card>
      )}

      {outcome && (
        <p className="text-xs text-text-secondary leading-relaxed">{outcome}</p>
      )}
    </div>
  );
}

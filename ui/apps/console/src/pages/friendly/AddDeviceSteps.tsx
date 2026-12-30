import { useState } from "react";
import Choices from "@/components/friendly/Choices";
import { Step, Steps } from "@/components/friendly/Steps";
import { useNamespaceLegacy } from "@/hooks/useNamespaceLegacy";
import InstallCommand from "@/pages/add-device/InstallCommand";
import {
  METHODS,
  PAIRING_METHODS,
  methodsForNewNamespace,
  type Method,
} from "@/pages/install/methods";
import { useAuthStore } from "@/stores/authStore";
import AboutTheScript from "./AboutTheScript";
import AcceptCode from "./AcceptCode";
import Arrivals from "./Arrivals";
import CodeField from "./CodeField";
import { useArrivals } from "./useArrivals";

function NothingYet({ pairs }: { pairs: boolean }) {
  return (
    <details className="mt-3 text-text-secondary">
      <summary className="friendly-link w-fit cursor-pointer">
        Taking too long?
      </summary>
      <ul className="mt-2 grid list-disc gap-1.5 pl-5">
        {pairs && (
          <>
            <li>Did the command finish? The link is in its last lines.</li>
            <li>
              Did the link expire? Run <code>shellhub-agent pair</code> on the
              device to get another.
            </li>
          </>
        )}
        <li>
          Can the device reach this server? Run{" "}
          <code>curl -I {window.location.origin}</code> on it.
        </li>
      </ul>
    </details>
  );
}

/**
 * The steps that add a device, as they happen: run the command, open the link the agent prints or
 * type its code, and see the device show up, which this watches for. In a new namespace the
 * command carries no credential where the installer can pair; snap and FreeBSD are left out, since
 * neither can. In a legacy namespace the command carries the tenant and there is no link: the
 * device registers by itself and waits for approval.
 */
export default function AddDeviceSteps() {
  const tenant = useAuthStore((s) => s.tenant) ?? "";
  const legacy = useNamespaceLegacy() === true;
  const [method, setMethod] = useState<Method>("auto");
  const [code, setCode] = useState("");
  const [letIn, setLetIn] = useState<string[]>([]);
  const { joined, waiting, failed } = useArrivals();
  const unseen = letIn.filter(
    (uid) => !joined.some((device) => device.uid === uid),
  );
  const here = joined.length + unseen.length > 0;

  const methods = legacy ? METHODS : methodsForNewNamespace();
  const selected = methods.find((m) => m.id === method) ?? methods[0];
  const pairs = !legacy && PAIRING_METHODS.includes(selected.id);
  const arrived = here || waiting.length > 0;

  return (
    <Steps>
      <Step
        title="Run this on your device"
        hint="Works on any Linux: a server, a Raspberry Pi, your laptop, WSL on Windows. No port to open."
        done={arrived || code !== ""}
      >
        <InstallCommand
          method={selected.id}
          credential={legacy ? { name: "TENANT_ID", value: tenant } : undefined}
          options={
            <div>
              <p className="mb-2 font-medium text-text-primary">
                How to install
              </p>
              <Choices
                choices={methods.map(({ id, label }) => ({
                  value: id,
                  label,
                }))}
                isPicked={(id) => id === selected.id}
                onPick={setMethod}
              />
              <p className="mt-2 text-sm text-text-secondary">
                {selected.description}
              </p>
            </div>
          }
        />
        {!selected.manual && <AboutTheScript />}
      </Step>

      {pairs && (
        <Step
          title="Open the link"
          hint={
            !code &&
            "The command ends by showing a link. Open it, or type the code here:"
          }
          done={here}
        >
          {code ? (
            <AcceptCode
              key={code}
              code={code}
              onAccepted={(uid) => {
                if (uid) setLetIn((uids) => [...uids, uid]);
                setCode("");
              }}
              onRestart={() => setCode("")}
            />
          ) : (
            <CodeField onCode={setCode} />
          )}
        </Step>
      )}

      <Step
        title={arrived ? "Your device is here" : "Connect"}
        hint={
          !arrived && (
            <span className="inline-flex items-center gap-1.5">
              <span
                className="friendly-dot motion-safe:animate-pulse"
                data-state="wait"
              />
              Waiting for your device…
            </span>
          )
        }
        done={here}
      >
        <div aria-live="polite">
          <Arrivals joined={joined} waiting={waiting} unseen={unseen} />
          {failed && (
            <p className="mt-2 text-sm text-accent-red">
              Could not check for new devices. Trying again.
            </p>
          )}
        </div>
        {!arrived && <NothingYet pairs={pairs} />}
      </Step>
    </Steps>
  );
}

import { CheckCircleIcon, XCircleIcon } from "@heroicons/react/24/outline";
import { WindowChrome } from "@shellhub/design-system/primitives";
import { useSearchParams } from "react-router-dom";
import ScreenIntro from "@/components/layout/ScreenIntro";

const NEXT_COMMANDS = ["shellhub ls", "shellhub ssh root@<device>"];

function Outcome({ ok }: { ok: boolean }) {
  const Icon = ok ? CheckCircleIcon : XCircleIcon;

  return (
    <div
      className={
        ok
          ? "w-11 h-11 mb-5 rounded-xl flex items-center justify-center bg-accent-green/10 border border-accent-green/20"
          : "w-11 h-11 mb-5 rounded-xl flex items-center justify-center bg-accent-red/10 border border-accent-red/20"
      }
    >
      <Icon
        className={ok ? "w-6 h-6 text-accent-green" : "w-6 h-6 text-accent-red"}
        strokeWidth={1.75}
      />
    </div>
  );
}

/**
 * Where the shellhub command line client sends the browser once it took over: after `shellhub
 * login` signed it in, with `declined` when the person denied the sign-in on the consent page, or
 * with `refused` when the browser came back from another server than the one the command signs
 * in to.
 * Nothing here is a secret, so it needs no session.
 */
export default function CliDone() {
  const [searchParams] = useSearchParams();

  if (searchParams.get("declined")) {
    return (
      <>
        <Outcome ok={false} />
        <ScreenIntro
          eyebrow="Command line"
          title="You declined the sign-in"
          lead="The command on this computer is not signed in. Run shellhub login again when you want to."
        />
      </>
    );
  }

  if (searchParams.get("refused")) {
    return (
      <>
        <Outcome ok={false} />
        <ScreenIntro
          eyebrow="Command line"
          title="This sign-in came back from another server"
          lead="The terminal refused it. Run shellhub login again and check the server address you gave it."
        />
      </>
    );
  }

  return (
    <>
      <Outcome ok />
      <ScreenIntro
        eyebrow="Command line"
        title="Signed in"
        lead="The shellhub command on this computer is signed in. Return to your terminal; you can close this tab."
      />
      <WindowChrome title="Try next">
        <pre className="text-accent-cyan whitespace-pre-wrap">
          {NEXT_COMMANDS.map((command) => (
            <span key={command} className="block">
              <span className="text-text-muted select-none">$ </span>
              {command}
            </span>
          ))}
        </pre>
      </WindowChrome>
    </>
  );
}

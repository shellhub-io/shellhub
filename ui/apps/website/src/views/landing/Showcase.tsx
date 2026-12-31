import { PlayIcon } from "@heroicons/react/24/solid";
import { cn } from "@shellhub/design-system/cn";
import { Reveal } from "@shellhub/design-system/components";
import type { ComponentType, ReactNode, SVGProps } from "react";
import IconRaspberryPi from "~icons/simple-icons/raspberrypi";
import IconUbuntu from "~icons/simple-icons/ubuntu";
import { useLocale } from "@/components/useLocale";
import { m } from "@/paraglide/messages";

const SEGMENTS = [
  m.landing_segment_iiot,
  m.landing_segment_energy,
  m.landing_segment_retail,
  m.landing_segment_robotics,
  m.landing_segment_telecom,
  m.landing_segment_oem,
];

type State = "on" | "refused";

function Dot({ state = "on" }: { state?: State }) {
  return (
    <span
      className={cn(
        "size-2.5 shrink-0",
        state === "on"
          ? "rounded-full bg-accent-green"
          : "rotate-45 rounded-[3px] bg-accent-red",
      )}
    />
  );
}

function Piece({
  className,
  children,
}: {
  className?: string;
  children: ReactNode;
}) {
  return (
    <div
      className={cn(
        "flex items-center gap-3 rounded-xl bg-surface px-4 py-3.5 text-[15px] shadow-sheet",
        className,
      )}
    >
      {children}
    </div>
  );
}

function Button({ children }: { children: ReactNode }) {
  return (
    <span className="ml-auto inline-flex shrink-0 items-center gap-1.5 rounded-lg bg-primary/10 px-3.5 py-1.5 text-sm font-semibold text-primary">
      {children}
    </span>
  );
}

function DeviceRow({
  icon: Icon,
  name,
  system,
}: {
  icon: ComponentType<SVGProps<SVGSVGElement>>;
  name: string;
  system: string;
}) {
  const locale = useLocale();
  return (
    <Piece>
      <Icon className="size-6 shrink-0 text-text-secondary" />
      <div className="min-w-0">
        <p className="truncate font-semibold text-text-primary">{name}</p>
        <p className="flex items-center gap-2 text-sm text-text-secondary">
          <Dot />
          <span className="truncate">{system}</span>
        </p>
      </div>
      <Button>{m.landing_show_connect({}, { locale })}</Button>
    </Piece>
  );
}

function ReachScene() {
  return (
    <>
      <DeviceRow
        icon={IconRaspberryPi}
        name="greenhouse-pi"
        system="Raspberry Pi OS"
      />
      <DeviceRow icon={IconUbuntu} name="gw-plant-02" system="Ubuntu 24.04" />
      <div className="theme-dark rounded-xl bg-background px-5 py-4 font-mono text-[13px] leading-[1.8] text-text-secondary shadow-sheet">
        <p className="break-all">
          <span className="text-accent-green">~ $ </span>
          <span className="text-text-primary">
            ssh ana@acme.greenhouse-pi@cloud.shellhub.io
          </span>
        </p>
        <p className="break-all">
          <span className="text-accent-green">ana@greenhouse-pi:~$ </span>
          <span className="text-text-primary">uptime</span>
        </p>
        <p>09:41 up 128 days, load average: 0.04</p>
      </div>
    </>
  );
}

function Rule({
  state,
  who,
  can,
  login,
  where,
}: {
  state: State;
  who: string;
  can: string;
  login: string;
  where: string;
}) {
  return (
    <Piece className="items-start leading-relaxed text-text-secondary">
      <span className="mt-[0.5em] flex">
        <Dot state={state} />
      </span>
      <p>
        <b className="font-semibold text-text-primary">{who}</b> {can}{" "}
        <b className="font-semibold text-text-primary">{login}</b> {where}
      </p>
    </Piece>
  );
}

function ControlScene() {
  const locale = useLocale();
  return (
    <>
      <Rule
        state="on"
        who={m.landing_show_rule_operators({}, { locale })}
        can={m.landing_show_rule_can({}, { locale })}
        login="deploy"
        where={m.landing_show_rule_production({}, { locale })}
      />
      <Rule
        state="on"
        who={m.landing_show_rule_ci({}, { locale })}
        can={m.landing_show_rule_can_one({}, { locale })}
        login="ops"
        where={m.landing_show_rule_staging({}, { locale })}
      />
      <Rule
        state="refused"
        who={m.landing_show_rule_nobody({}, { locale })}
        can={m.landing_show_rule_logs_in({}, { locale })}
        login="root"
        where={m.landing_show_rule_anywhere({}, { locale })}
      />
    </>
  );
}

function SessionRow({
  state = "on",
  who,
  did,
  device,
  children,
}: {
  state?: State;
  who: string;
  did: string;
  device: string;
  children: ReactNode;
}) {
  return (
    <Piece className="text-text-secondary">
      <Dot state={state} />
      <p className="min-w-0">
        <b className="font-semibold text-text-primary">{who}</b> {did}{" "}
        <b className="font-semibold text-text-primary">{device}</b>
      </p>
      {children}
    </Piece>
  );
}

function AuditScene() {
  const locale = useLocale();
  const play = (
    <Button>
      <PlayIcon className="size-3.5" />
      {m.landing_show_play({}, { locale })}
    </Button>
  );
  return (
    <>
      <SessionRow
        who="Ana"
        did={m.landing_feed_shell_done({}, { locale })}
        device="greenhouse-pi"
      >
        {play}
      </SessionRow>
      <SessionRow
        who="Claude"
        did={m.landing_feed_shell_done({}, { locale })}
        device="gw-plant-02"
      >
        {play}
      </SessionRow>
      <SessionRow
        state="refused"
        who="Kenji"
        did={m.landing_feed_shell_tried({}, { locale })}
        device="kiosk-mx-07"
      >
        <span className="ml-auto shrink-0 text-sm font-semibold text-accent-red">
          {m.landing_show_refused({}, { locale })}
        </span>
      </SessionRow>
    </>
  );
}

function Panel({
  title,
  body,
  wide = false,
  children,
}: {
  title: string;
  body: string;
  wide?: boolean;
  children: ReactNode;
}) {
  return (
    <Reveal className={cn(wide && "lg:col-span-2")}>
      <div
        className={cn(
          "site-sheet grid h-full gap-8 p-3",
          wide
            ? "lg:grid-cols-[minmax(0,1fr)_minmax(0,1.25fr)] lg:items-center"
            : "grid-rows-[auto_1fr]",
        )}
      >
        <div className={cn("px-4 pt-6 sm:px-7", wide && "lg:py-8 lg:pl-10")}>
          <h2
            className={cn(
              "text-balance font-semibold",
              wide
                ? "text-[clamp(1.9rem,3.4vw,2.8rem)] leading-tight"
                : "text-[clamp(1.5rem,2.4vw,2rem)] leading-tight",
            )}
          >
            {title}
          </h2>
          <p className="mt-3 text-pretty text-[17px] leading-relaxed text-text-secondary">
            {body}
          </p>
        </div>
        <div
          aria-hidden="true"
          data-markdown-skip
          className="grid content-center gap-3 rounded-[20px] bg-gradient-to-br from-primary/20 to-primary/[0.06] p-4 sm:p-8"
        >
          {children}
        </div>
      </div>
    </Reveal>
  );
}

/**
 * The landing section right under the hero: what a team does with ShellHub, reach a device, decide
 * who logs in and see what was done, each told next to the pieces of the console that do it, and the kinds of fleet the product is built for underneath. The
 * drawn pieces use made-up names and repeat the text, so they are hidden from assistive technology
 * and left out of the page's Markdown copy.
 */
export function Showcase() {
  const locale = useLocale();
  return (
    <section className="relative z-raised mx-auto -mt-20 grid max-w-7xl gap-5 px-4 pb-10 sm:px-8 lg:grid-cols-2">
      <Panel
        wide
        title={m.landing_show_reach_title({}, { locale })}
        body={m.landing_show_reach_body({}, { locale })}
      >
        <ReachScene />
      </Panel>
      <Panel
        title={m.landing_show_control_title({}, { locale })}
        body={m.landing_show_control_body({}, { locale })}
      >
        <ControlScene />
      </Panel>
      <Panel
        title={m.landing_show_audit_title({}, { locale })}
        body={m.landing_show_audit_body({}, { locale })}
      >
        <AuditScene />
      </Panel>
      <div className="flex flex-wrap items-center justify-center gap-x-9 gap-y-3 px-4 pt-4 lg:col-span-2 text-[15px] text-text-secondary">
        <span
          data-markdown-skip
          className="basis-full text-center text-[15px] font-semibold text-primary sm:basis-auto"
        >
          {m.landing_built_for({}, { locale })}
        </span>
        <div className="grid grid-cols-2 gap-x-6 gap-y-2 sm:flex sm:flex-wrap sm:justify-center sm:gap-x-9">
          {SEGMENTS.map((segment) => (
            <span key={segment({}, { locale: "en" })}>
              {segment({}, { locale })}
            </span>
          ))}
        </div>
      </div>
    </section>
  );
}

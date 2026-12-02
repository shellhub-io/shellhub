import type { ReactNode } from "react";
import { C } from "@shellhub/design-system/constants";
import { cn } from "@shellhub/design-system/cn";
import { withAlpha } from "@/lib/color";
import { PageSection } from "@/components/PageBlocks";

const BLUE = C.primary;
const GREEN = C.green;
const WIRE = C.borderLight;

const STEPS: { title: string; body: ReactNode }[] = [
  {
    title: "Devices dial out",
    body: "The agent on each device keeps its own outbound HTTPS connection to ShellHub. No inbound port, no change to the site's NAT or firewall.",
  },
  {
    title: "Your team connects in",
    body: (
      <>
        Standard SSH to ShellHub. The address names the login, namespace and
        device:{" "}
        <code className="mt-2 block font-mono text-[11.5px] text-text-primary">
          <span className="whitespace-nowrap">ssh root@acme.pi-kitchen</span>
          <wbr />
          <span className="whitespace-nowrap">@cloud.shellhub.io</span>
        </code>
      </>
    ),
  },
  {
    title: "The gateway decides",
    body: "The SSH key must belong to a member or an API key. Then a policy must allow that member, role or API key, the device's tag and the login. No allow means no access, and a deny always wins.",
  },
  {
    title: "Session to the device",
    body: "An allowed session goes down that device's own connection and is written to the session history.",
  },
];

interface BoxProps {
  x: number;
  y: number;
  w: number;
  name: string;
  sub: string;
  stroke?: string;
  dashed?: boolean;
  dot?: boolean;
}

const BOX_H = 52;

function Box({
  x,
  y,
  w,
  name,
  sub,
  stroke = C.borderLight,
  dashed,
  dot,
}: BoxProps) {
  const textX = x + (dot ? 34 : 18);
  return (
    <g>
      <rect
        x={x}
        y={y}
        width={w}
        height={BOX_H}
        rx={9}
        fill={C.card}
        stroke={stroke}
        strokeDasharray={dashed ? "4 4" : undefined}
      />
      {dot && <circle cx={x + 20} cy={y + BOX_H / 2} r={4} fill={GREEN} />}
      <text
        x={textX}
        y={y + 23}
        className="fill-text-primary font-sans text-[13px] font-semibold"
      >
        {name}
      </text>
      <text
        x={textX}
        y={y + 40}
        className="fill-text-secondary font-mono text-[11px]"
      >
        {sub}
      </text>
    </g>
  );
}

function ZoneLabel({
  x,
  y,
  children,
  accent,
}: {
  x: number;
  y: number;
  children: string;
  accent?: boolean;
}) {
  return (
    <text
      x={x}
      y={y}
      className={cn(
        accent ? "fill-primary-light" : "fill-text-muted",
        "font-mono text-[10.5px] font-semibold uppercase tracking-[0.1em]",
      )}
    >
      {children}
    </text>
  );
}

function Callout({ n, x, y }: { n: number; x: number; y: number }) {
  return (
    <g>
      <circle cx={x} cy={y} r={11} fill={C.bg} stroke={BLUE} />
      <text
        x={x}
        y={y + 4}
        textAnchor="middle"
        className="fill-primary font-mono text-[11px] font-semibold"
      >
        {n}
      </text>
    </g>
  );
}

function Markers({ id }: { id: string }) {
  return (
    <defs>
      <marker
        id={`${id}-blue`}
        viewBox="0 0 10 10"
        refX="9"
        refY="5"
        markerWidth="7"
        markerHeight="7"
        orient="auto"
      >
        <path d="M0 0L10 5L0 10z" fill={BLUE} />
      </marker>
      <marker
        id={`${id}-wire`}
        viewBox="0 0 10 10"
        refX="9"
        refY="5"
        markerWidth="7"
        markerHeight="7"
        orient="auto"
      >
        <path d="M0 0L10 5L0 10z" fill={WIRE} />
      </marker>
    </defs>
  );
}

const DIAGRAM_LABEL =
  "ShellHub sits between your team and your devices. Each device connects out to it; your team connects in, and it relays allowed sessions over that device's connection.";

const DEVICES = [
  { name: "gw-mining-03", platform: "arm64" },
  { name: "kiosk-mx-07", platform: "x86_64" },
  { name: "pi-kitchen", platform: "Yocto" },
  { name: "line-plc-22", platform: "container" },
];

const LANDSCAPE_DEVICES = DEVICES.map((d, i) => ({
  name: d.name,
  sub: `agent · ${d.platform}`,
  y: 84 + i * 68,
  lane: 760 + i * 15,
  entry: 340 + i * 12,
}));

const SESSION_DEVICE = 2;

function LandscapeDiagram() {
  const session = LANDSCAPE_DEVICES[SESSION_DEVICE];
  return (
    <svg
      viewBox="0 0 1120 420"
      fill="none"
      className="hidden h-auto w-full lg:block"
      role="img"
      aria-label={DIAGRAM_LABEL}
    >
      <Markers id="hiw-l" />

      <rect
        x={10}
        y={30}
        width={250}
        height={370}
        rx={12}
        stroke={C.border}
        strokeDasharray="5 5"
      />
      <ZoneLabel x={30} y={56}>
        Your team
      </ZoneLabel>
      <rect
        x={380}
        y={30}
        width={360}
        height={370}
        rx={12}
        stroke={BLUE}
        strokeOpacity={0.35}
        fill={withAlpha(C.primary, 0.04)}
      />
      <ZoneLabel x={400} y={56} accent>
        ShellHub · Cloud, dedicated or on-premises
      </ZoneLabel>
      <rect
        x={860}
        y={30}
        width={250}
        height={370}
        rx={12}
        stroke={C.border}
        strokeDasharray="5 5"
      />
      <ZoneLabel x={880} y={56}>
        Your sites · behind NAT
      </ZoneLabel>

      <Box
        x={40}
        y={84}
        w={190}
        name="Engineers"
        sub="ssh, sftp, web terminal"
      />
      <Box
        x={40}
        y={184}
        w={190}
        name="Automation"
        sub="CI jobs with API keys"
      />
      <Box
        x={40}
        y={284}
        w={190}
        name="Identity provider"
        sub="SAML SSO · Enterprise"
        dashed
      />

      <Box
        x={410}
        y={84}
        w={300}
        name="SSH gateway"
        sub="reads login, namespace and device"
      />
      <Box x={410} y={170} w={140} name="Identities" sub="key → member" />
      <Box x={570} y={170} w={140} name="Policies" sub="deny by default" />
      <Box
        x={410}
        y={256}
        w={140}
        name="Session history"
        sub="who · from · when"
      />
      <Box
        x={410}
        y={330}
        w={300}
        name="Agent tunnels"
        sub="one connection per device"
      />

      {LANDSCAPE_DEVICES.map((d) => (
        <Box
          key={d.name}
          x={890}
          y={d.y}
          w={190}
          name={d.name}
          sub={d.sub}
          dot
        />
      ))}

      <path
        d="M230 210H300V110M230 110H403"
        stroke={BLUE}
        strokeWidth={1.6}
        markerEnd="url(#hiw-l-blue)"
      />
      <path
        d="M230 310H330V196H403"
        stroke={WIRE}
        strokeDasharray="4 4"
        markerEnd="url(#hiw-l-wire)"
      />
      <text x={338} y={262} className="fill-text-muted font-mono text-[11px]">
        sign-in
      </text>

      <path
        d="M480 136V169"
        stroke={BLUE}
        strokeWidth={1.6}
        markerEnd="url(#hiw-l-blue)"
      />
      <path
        d="M550 196H569"
        stroke={BLUE}
        strokeWidth={1.6}
        markerEnd="url(#hiw-l-blue)"
      />
      <path
        d="M640 222V329"
        stroke={BLUE}
        strokeWidth={1.6}
        markerEnd="url(#hiw-l-blue)"
      />
      <path
        d="M640 282H551"
        stroke={BLUE}
        strokeWidth={1.6}
        markerEnd="url(#hiw-l-blue)"
      />

      {LANDSCAPE_DEVICES.map((d) => (
        <path
          key={d.name}
          d={`M890 ${d.y + 26}H${d.lane}V${d.entry}H711`}
          stroke={WIRE}
          strokeWidth={1.6}
          markerEnd="url(#hiw-l-wire)"
        />
      ))}
      <path
        d={`M716 ${session.entry}H${session.lane}V${session.y + 26}H889`}
        stroke={BLUE}
        strokeWidth={2}
        markerEnd="url(#hiw-l-blue)"
      />
      <text
        x={800}
        y={394}
        textAnchor="middle"
        className="fill-text-muted font-mono text-[11px]"
      >
        outbound HTTPS
      </text>

      <Callout n={1} x={845} y={110} />
      <Callout n={2} x={340} y={110} />
      <Callout n={3} x={560} y={153} />
      <Callout n={4} x={840} y={session.y + 26} />
    </svg>
  );
}

const PORTRAIT_DEVICES = DEVICES.map((d, i) => ({
  name: d.name,
  sub: d.platform,
  y: 580 + i * 64,
  lane: 92 - i * 16,
}));

function PortraitDiagram() {
  const session = PORTRAIT_DEVICES[SESSION_DEVICE];
  return (
    <svg
      viewBox="0 0 360 860"
      fill="none"
      className="mx-auto block h-auto w-full max-w-[420px] lg:hidden"
      data-markdown-skip
      role="img"
      aria-label={DIAGRAM_LABEL}
    >
      <Markers id="hiw-p" />

      <rect
        x={10}
        y={10}
        width={340}
        height={110}
        rx={12}
        stroke={C.border}
        strokeDasharray="5 5"
      />
      <ZoneLabel x={24} y={34}>
        Your team
      </ZoneLabel>
      <Box x={24} y={48} w={150} name="Engineers" sub="ssh, sftp, web" />
      <Box x={186} y={48} w={150} name="Automation" sub="API keys" />

      <rect
        x={10}
        y={150}
        width={340}
        height={360}
        rx={12}
        stroke={BLUE}
        strokeOpacity={0.35}
        fill={withAlpha(C.primary, 0.04)}
      />
      <ZoneLabel x={24} y={174} accent>
        ShellHub
      </ZoneLabel>
      <Box
        x={30}
        y={190}
        w={300}
        name="SSH gateway"
        sub="reads login, namespace, device"
      />
      <Box x={30} y={276} w={140} name="Identities" sub="key → member" />
      <Box x={190} y={276} w={140} name="Policies" sub="deny by default" />
      <Box
        x={30}
        y={362}
        w={140}
        name="Session history"
        sub="who · from · when"
      />
      <Box
        x={30}
        y={440}
        w={300}
        name="Agent tunnels"
        sub="one connection per device"
      />

      <rect
        x={10}
        y={540}
        width={340}
        height={310}
        rx={12}
        stroke={C.border}
        strokeDasharray="5 5"
      />
      <ZoneLabel x={120} y={564}>
        Your sites · behind NAT
      </ZoneLabel>
      {PORTRAIT_DEVICES.map((d) => (
        <Box
          key={d.name}
          x={110}
          y={d.y}
          w={226}
          name={d.name}
          sub={`agent · ${d.sub}`}
          dot
        />
      ))}

      <path
        d="M261 100V135H180M99 100V135H180V189"
        stroke={BLUE}
        strokeWidth={1.6}
        markerEnd="url(#hiw-p-blue)"
      />
      <path
        d="M100 242V275"
        stroke={BLUE}
        strokeWidth={1.6}
        markerEnd="url(#hiw-p-blue)"
      />
      <path
        d="M170 302H189"
        stroke={BLUE}
        strokeWidth={1.6}
        markerEnd="url(#hiw-p-blue)"
      />
      <path
        d="M260 328V439"
        stroke={BLUE}
        strokeWidth={1.6}
        markerEnd="url(#hiw-p-blue)"
      />
      <path
        d="M260 388H171"
        stroke={BLUE}
        strokeWidth={1.6}
        markerEnd="url(#hiw-p-blue)"
      />

      {PORTRAIT_DEVICES.map((d) => (
        <path
          key={d.name}
          d={`M110 ${d.y + 26}H${d.lane}V493`}
          stroke={WIRE}
          strokeWidth={1.6}
          markerEnd="url(#hiw-p-wire)"
        />
      ))}
      <path
        d={`M${session.lane} 497V${session.y + 26}H109`}
        stroke={BLUE}
        strokeWidth={2}
        markerEnd="url(#hiw-p-blue)"
      />
      <text x={146} y={529} className="fill-text-muted font-mono text-[11px]">
        outbound HTTPS
      </text>

      <Callout n={1} x={128} y={525} />
      <Callout n={2} x={220} y={135} />
      <Callout n={3} x={180} y={259} />
      <Callout n={4} x={86} y={session.y + 26} />
    </svg>
  );
}

/**
 * Landing section that explains how a login travels as a reference architecture: your team,
 * the ShellHub gateway and your sites as three zones, with the four numbered steps of the path
 * described under the drawing. Phones get the same drawing stacked top to bottom.
 */
export function HowItWorks() {
  return (
    <PageSection
      eyebrow="How it works"
      title={
        <>
          The device dials out.{" "}
          <span className="text-primary">Your team dials in.</span>
        </>
      }
      lead="Devices connect out to ShellHub; your team and its automation connect in. Every login is checked at the gateway, and only allowed sessions travel down to a device."
    >
      <div className="mt-12">
        <LandscapeDiagram />
        <PortraitDiagram />

        <ol className="mt-7 grid gap-6 border-t border-border px-2 pt-6 [counter-reset:step] sm:grid-cols-2 sm:px-0 lg:grid-cols-4">
          {STEPS.map((s) => (
            <li key={s.title} className="flex gap-3 [counter-increment:step]">
              <span
                aria-hidden="true"
                className="flex h-[22px] w-[22px] flex-none items-center justify-center rounded-full border border-primary font-mono text-[11px] font-semibold text-primary before:content-[counter(step)]"
              />
              <div className="min-w-0">
                <h3 className="text-[15px] font-semibold">{s.title}</h3>
                <div className="mt-1.5 text-[13.5px] leading-relaxed text-text-secondary">
                  {s.body}
                </div>
              </div>
            </li>
          ))}
        </ol>
      </div>
    </PageSection>
  );
}

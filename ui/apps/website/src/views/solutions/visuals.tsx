import type { ComponentType, ReactNode, SVGProps } from "react";
import { cn } from "@shellhub/design-system/cn";
import { ShellHubCloudIcon } from "@shellhub/design-system/primitives";
import { C } from "@shellhub/design-system/constants";
import { withAlpha } from "@/lib/color";
import { useLocale } from "@/components/useLocale";
import { m } from "@/paraglide/messages";

interface Node {
  label: string;
  sub: string;
  icon?: ComponentType<SVGProps<SVGSVGElement>>;
}

/**
 * The product as a picture: a screenshot of the real console, shown under the product and
 * use-cases heroes, or a diagram of who reaches what through the gateway, drawn like the
 * landing's reference architecture: the people and systems on the left, ShellHub in the middle,
 * and the site on the right with the one box that runs the agent and the equipment behind it.
 */
export type Visual =
  | { kind: "image"; src: string; alt: string }
  | {
      kind: "diagram";
      from: Node[];
      gateway: Node;
      site: { label: string; edge: string; agent: Node; targets: Node[] };
    };

/**
 * Renders a Visual. Every visual sits next to text that already says what it shows, so it is
 * hidden from assistive technology.
 */
export function VisualView({ visual }: { visual: Visual }) {
  return (
    <div aria-hidden="true">
      {visual.kind === "image" ? (
        <img
          src={visual.src}
          alt={visual.alt}
          className="block w-full rounded-[14px] border border-border-light shadow-showcase"
        />
      ) : (
        <Diagram {...visual} />
      )}
    </div>
  );
}

function Box({ node, tone }: { node: Node; tone?: "gateway" | "device" }) {
  return (
    <div
      className={cn(
        "rounded-lg border px-3.5 py-2.5",
        tone === "gateway" &&
          "border-primary/70 bg-gradient-to-br from-primary/25 to-accent-cyan/10 shadow-[0_0_32px_-6px_theme(colors.accent.cyan/45%)]",
        tone === "device" &&
          "border-accent-green/50 bg-accent-green/[0.07] shadow-[0_0_24px_-8px_theme(colors.accent.green/50%)]",
        !tone && "border-border-light bg-background",
      )}
    >
      <p className="text-[13px] font-semibold text-text-primary">
        {node.label}
      </p>
      <p className="mt-0.5 font-mono text-[11px] text-text-muted">{node.sub}</p>
    </div>
  );
}

function Arrow({
  dashed = false,
  delay = "0s",
}: {
  dashed?: boolean;
  delay?: string;
}) {
  return (
    <div className="relative hidden items-center lg:flex" aria-hidden="true">
      <span
        className={cn(
          "block h-px w-full",
          dashed
            ? "border-t border-dashed border-text-muted/60"
            : "bg-gradient-to-r from-primary to-accent-cyan",
        )}
      />
      <span className="-ml-1 h-0 w-0 border-y-4 border-l-[6px] border-y-transparent border-l-accent-cyan" />
      <span
        className="absolute top-1/2 h-1.5 w-1.5 -translate-x-1/2 -translate-y-1/2 rounded-full bg-text-primary shadow-[0_0_12px_3px_theme(colors.accent.cyan/80%)] animate-[flow_2.6s_linear_infinite] motion-reduce:hidden"
        style={{ animationDelay: delay }}
      />
    </div>
  );
}

function Diagram({
  from,
  gateway,
  site,
}: Extract<Visual, { kind: "diagram" }>) {
  return (
    <div className="rounded-[14px] border border-border bg-background p-6 sm:p-8">
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_56px_minmax(0,0.9fr)_56px_minmax(0,1.35fr)] lg:items-center">
        <div className="grid gap-3">
          {from.map((n) => (
            <Box key={n.label} node={n} />
          ))}
        </div>
        <Arrow />
        <Box node={gateway} tone="gateway" />
        <Arrow dashed delay="1.3s" />
        <div className="rounded-xl border border-dashed border-accent-yellow/40 p-4">
          <div className="mb-3 flex items-baseline justify-between gap-3">
            <p className="text-[13px] font-semibold text-text-primary">
              {site.label}
            </p>
            <p className="font-mono text-[11px] text-accent-yellow">
              {site.edge}
            </p>
          </div>
          <Box node={site.agent} tone="device" />
          <div className="mt-3 grid gap-2 border-t border-border pt-3 sm:grid-cols-3">
            {site.targets.map((t) => (
              <div
                key={t.label}
                className="rounded-md border border-dashed border-border-light px-3 py-2"
              >
                <p className="font-mono text-[12px] text-text-primary">
                  {t.label}
                </p>
                <p className="font-mono text-[10.5px] text-text-muted">
                  {t.sub}
                </p>
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}

/**
 * The small illustration a highlighted card carries with its text: a member's keys, the ssh
 * config that reaches a device, or customers kept apart in namespaces.
 */
export type Art = "namespaces" | "keys" | "ssh-config";

function ArtFrame({ children }: { children: ReactNode }) {
  return (
    <div aria-hidden="true" className="font-mono text-[11.5px]">
      {children}
    </div>
  );
}

function Namespaces() {
  const locale = useLocale();
  const spaces = [
    { name: "acme", devices: 4 },
    { name: "globex", devices: 3 },
    { name: "initech", devices: 5 },
  ];
  return (
    <ArtFrame>
      <div className="grid grid-cols-3 gap-3">
        {spaces.map((s) => (
          <div
            key={s.name}
            className="rounded-lg border border-primary/30 bg-primary/[0.06] p-3"
          >
            <p className="text-text-primary">{s.name}</p>
            <div className="mt-3 flex flex-wrap gap-1.5">
              {Array.from({ length: s.devices }, (_, i) => (
                <i
                  key={i}
                  className="h-2 w-2 rounded-full bg-accent-green/80"
                />
              ))}
            </div>
          </div>
        ))}
      </div>
      <p className="mt-3 text-center text-[10.5px] text-text-muted">
        {m.visual_namespaces_note({}, { locale })}
      </p>
    </ArtFrame>
  );
}

function KeyRow({
  name,
  owner,
  state,
  tone,
}: {
  name: string;
  owner: string;
  state: string;
  tone: "ok" | "warn";
}) {
  return (
    <div className="grid grid-cols-[1.1fr_1fr_auto] gap-3 border-b border-border py-2.5 last:border-b-0">
      <span className="text-text-primary">{name}</span>
      <span className="text-text-secondary">{owner}</span>
      <span
        className={tone === "ok" ? "text-accent-green" : "text-accent-yellow"}
      >
        {state}
      </span>
    </div>
  );
}

function Keys() {
  const locale = useLocale();
  const approved = m.visual_key_approved({}, { locale });
  return (
    <ArtFrame>
      <p className="mb-2 text-[10.5px] text-text-muted">
        {m.visual_keys_title({}, { locale })}
      </p>
      <KeyRow name="laptop-2026" owner="ana" state={approved} tone="ok" />
      <KeyRow name="workstation-lab" owner="ana" state={approved} tone="ok" />
      <KeyRow name="deploy" owner="api key" state={approved} tone="ok" />
      <KeyRow
        name="SHA256:9f2c…"
        owner={m.visual_key_unknown({}, { locale })}
        state={m.visual_key_waiting({}, { locale })}
        tone="warn"
      />
    </ArtFrame>
  );
}

function SshConfig() {
  const lines = [
    ["Host", "plant"],
    ["  HostName", "cloud.shellhub.io"],
    ["  User", "ana@acme.gw-plant-02"],
    ["", ""],
    ["~ $", "ssh plant -L 5432:db.plant.local:5432"],
  ];
  return (
    <ArtFrame>
      <p className="mb-2 text-[10.5px] text-text-muted">~/.ssh/config</p>
      {lines.map(([k, v], i) => (
        <p key={i} className="whitespace-pre leading-[1.9]">
          <span
            className={k === "~ $" ? "text-accent-green" : "text-text-muted"}
          >
            {k}
          </span>{" "}
          <span className="text-text-primary">{v}</span>
        </p>
      ))}
    </ArtFrame>
  );
}

/**
 * The illustration for art, drawn small beside a large bento card's text or under the featured
 * card's. It repeats what the card says, so it is hidden from assistive technology; a card
 * without art has no illustration.
 */
export function CardArt({ art }: { art: Art }) {
  if (art === "keys") return <Keys />;
  if (art === "ssh-config") return <SshConfig />;
  return <Namespaces />;
}

type Icon = ComponentType<SVGProps<SVGSVGElement>>;

const MONO = {
  line: "rgba(255,255,255,0.32)",
  soft: "rgba(255,255,255,0.14)",
};

/**
 * What a hero's diagram draws below ShellHub: one network, with the device that runs the agent
 * as a chip and the services behind it as cards, or several sites, each a dashed boundary with
 * one device in it and the site's name below.
 */
export type HeroArtSpec = (
  | { source: string }
  | {
      team: { label: string; members: { name: string; icon: Icon }[] }[];
    }
) &
  (
    | {
        layout: "network";
        agent: string;
        label: string;
        items: { icon: Icon; label: string }[];
      }
    | {
        layout: "sites";
        sites: { label: string; icon: Icon; device: string }[];
      }
  );

const W = 440;
const H = 400;

function Line({ d, color }: { d: string; color: string }) {
  return (
    <path
      d={d}
      fill="none"
      stroke={color}
      strokeWidth={1.3}
      strokeDasharray="5 6"
      className="motion-safe:animate-[dash_1.4s_linear_infinite]"
    />
  );
}

function fan(
  x: number,
  from: number,
  turn: number,
  xs: number[],
  to: number,
): { d: string; head?: [number, number] }[] {
  if (xs.length === 1 && xs[0] === x) {
    return [{ d: `M${x} ${from} V${to}`, head: [x, to] }];
  }
  return [
    { d: `M${x} ${from} V${turn}` },
    { d: `M${x} ${turn} H${Math.min(...xs)}` },
    { d: `M${x} ${turn} H${Math.max(...xs)}` },
    ...xs.map((t) => ({
      d: `M${t} ${turn} V${to}`,
      head: [t, to] as [number, number],
    })),
  ];
}

function Head({ x, y, color }: { x: number; y: number; color: string }) {
  return (
    <path
      d={`M${x - 4} ${y - 6} L${x + 4} ${y - 6} L${x} ${y} Z`}
      fill={color}
    />
  );
}

function Card({
  icon: Icon,
  label,
  x,
  y,
  w,
}: {
  icon: Icon;
  label: string;
  x: number;
  y: number;
  w: number;
}) {
  return (
    <div
      className="absolute flex h-14 -translate-x-1/2 flex-col items-center justify-center gap-1.5 rounded-md border border-white/10 bg-card"
      style={{ left: x, top: y, width: w }}
    >
      <Icon className="h-5 w-5 text-text-secondary" />
      <span className="max-w-full truncate px-2 font-mono text-[10.5px] text-text-secondary">
        {label}
      </span>
    </div>
  );
}

/**
 * HeroArt draws a small monochrome diagram for a hero, top to bottom: one source as a label or a
 * team as avatars converging on it, the ShellHub mark in a round node, and below it either one
 * network or several sites, joined by dashed lines that end in arrowheads. It is decorative; the
 * hero's text says the same thing.
 */
export function HeroArt({ spec }: { spec: HeroArtSpec }) {
  const mid = W / 2;
  const y = { source: 70, node: 150 };
  const nodeBottom = y.node + 34;

  const nodeTop = y.node - 34;
  const groups = "team" in spec ? spec.team : [];
  const team = groups.flatMap((g) => g.members);
  const teamXs = team.map((_, i) =>
    team.length === 1 ? mid : mid - 185 + (i * 370) / (team.length - 1),
  );
  const groupXs = groups.map((g, gi) => {
    const start = groups.slice(0, gi).reduce((n, x) => n + x.members.length, 0);
    return (teamXs[start] + teamXs[start + g.members.length - 1]) / 2;
  });
  const avatarY = 16;
  const teamRoom = "team" in spec ? 50 : 0;
  const merge = nodeTop - (226 - nodeBottom);
  const lines: { d: string; head?: [number, number] }[] =
    "team" in spec
      ? [
          ...teamXs.map((x) => ({ d: `M${x} ${avatarY + 22} V${merge}` })),
          { d: `M${Math.min(...teamXs)} ${merge} H${mid}` },
          { d: `M${Math.max(...teamXs)} ${merge} H${mid}` },
          { d: `M${mid} ${merge} V${nodeTop}`, head: [mid, nodeTop] },
        ]
      : [
          { d: `M${mid} 0 V${y.source - 12}`, head: [mid, y.source - 12] },
          { d: `M${mid} ${y.source + 12} V${nodeTop}`, head: [mid, nodeTop] },
        ];

  let body: ReactNode;
  if (spec.layout === "network") {
    const box = { top: 222, height: 140, left: 50, width: W - 100 };
    const chipY = box.top + 30;
    const cardY = box.top + 62;
    const n = spec.items.length;
    const cardW = n > 2 ? 96 : 130;
    const span = n > 2 ? 208 : 150;
    const xs = Array.from({ length: n }, (_, i) =>
      n === 1 ? mid : mid - span / 2 + (i * span) / (n - 1),
    );
    lines.push({
      d: `M${mid} ${nodeBottom} V${chipY - 12}`,
      head: [mid, chipY - 12],
    });
    lines.push(...fan(mid, chipY + 12, chipY + 24, xs, cardY));
    body = (
      <>
        <div
          className="absolute rounded-xl border"
          style={{ ...box, borderColor: MONO.soft }}
        />
        <p
          className="absolute w-full text-center font-mono text-[10.5px] text-text-muted"
          style={{ top: box.top + box.height + 8 }}
        >
          {spec.label}
        </p>
        <span
          className="absolute flex -translate-x-1/2 -translate-y-1/2 items-center gap-1.5 whitespace-nowrap rounded-md border border-white/15 bg-surface px-2.5 py-1 font-mono text-[11px] text-text-primary"
          style={{ left: mid, top: chipY }}
        >
          <ShellHubCloudIcon className="h-3 w-3" />
          {spec.agent}
        </span>
        {spec.items.map((it, i) => (
          <Card
            key={it.label}
            icon={it.icon}
            label={it.label}
            x={xs[i]}
            y={cardY}
            w={cardW}
          />
        ))}
      </>
    );
  } else {
    const n = spec.sites.length;
    const siteW = 112;
    const span = 260;
    const xs = Array.from({ length: n }, (_, i) =>
      n === 1 ? mid : mid - span / 2 + (i * span) / (n - 1),
    );
    const siteTop = 262;
    const cardY = siteTop + 12;
    const turn = 226;
    lines.push(...fan(mid, nodeBottom, turn, xs, cardY));
    body = (
      <>
        {spec.sites.map((site, i) => (
          <div key={site.label}>
            <div
              className="absolute -translate-x-1/2 rounded-xl border border-dashed"
              style={{
                left: xs[i],
                top: siteTop,
                width: siteW,
                height: 80,
                borderColor: MONO.soft,
              }}
            />
            <Card
              icon={site.icon}
              label={site.device}
              x={xs[i]}
              y={cardY}
              w={siteW - 20}
            />
            <p
              className="absolute -translate-x-1/2 whitespace-nowrap font-mono text-[10.5px] text-text-muted"
              style={{ left: xs[i], top: siteTop + 88 }}
            >
              {site.label}
            </p>
          </div>
        ))}
      </>
    );
  }

  return (
    <div
      aria-hidden="true"
      className="relative mx-auto"
      style={{ width: W, height: H + teamRoom }}
    >
      <div className="absolute inset-x-0" style={{ top: teamRoom, height: H }}>
        <div
          className="pointer-events-none absolute left-1/2 top-[150px] h-[320px] w-[320px] -translate-x-1/2 -translate-y-1/2 rounded-full blur-[90px]"
          style={{ background: withAlpha(C.primary, 0.35) }}
        />
        {body}
        <svg
          className="absolute inset-0"
          width={W}
          height={H}
          viewBox={`0 0 ${W} ${H}`}
        >
          {lines.map((l) => (
            <g key={l.d}>
              <Line d={l.d} color={MONO.line} />
              {l.head && <Head x={l.head[0]} y={l.head[1]} color={MONO.line} />}
            </g>
          ))}
        </svg>
        {"source" in spec ? (
          <span
            className="absolute -translate-x-1/2 -translate-y-1/2 whitespace-nowrap rounded-md border border-white/15 bg-surface px-2.5 py-1 font-mono text-[11px] text-text-secondary"
            style={{ left: mid, top: y.source }}
          >
            {spec.source}
          </span>
        ) : (
          <>
            {groups.map((g, i) => (
              <span
                key={g.label}
                className="absolute -translate-x-1/2 whitespace-nowrap font-mono text-[10.5px] text-text-muted"
                style={{ left: groupXs[i], top: avatarY - 38 }}
              >
                {g.label}
              </span>
            ))}
            {team.map((m, i) => (
              <span
                key={m.name}
                title={m.name}
                className="absolute flex size-11 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full border bg-card text-text-primary"
                style={{
                  left: teamXs[i],
                  top: avatarY,
                  borderColor: MONO.soft,
                }}
              >
                <m.icon className="size-7" />
              </span>
            ))}
          </>
        )}
        <div
          className="absolute flex h-[68px] w-[68px] -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full border border-primary-light/60 bg-primary"
          style={{
            left: mid,
            top: y.node,
            boxShadow: `0 0 40px -4px ${withAlpha(C.primary, 0.6)}`,
          }}
        >
          <ShellHubCloudIcon variant="inverted" className="h-8 w-8" />
        </div>
      </div>
    </div>
  );
}

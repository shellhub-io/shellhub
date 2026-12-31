import { FONT_MONO } from "@shellhub/design-system/constants";
import type { ReactNode } from "react";
import { useLocale } from "@/components/useLocale";
import { withAlpha } from "@/lib/color";
import { C, FONT_SANS } from "@/lib/palette";
import { m } from "@/paraglide/messages";

const LINE = C.primaryLight;
const MUTED = C.textMuted;
const EDGE = C.yellow;

function Frame({ children, label }: { children: ReactNode; label: string }) {
  return (
    <div
      className="mt-12 overflow-x-auto rounded-2xl border border-border bg-background p-6 sm:p-10"
      aria-hidden="true"
    >
      <svg
        viewBox="0 0 1100 340"
        className="block min-w-[720px] w-full"
        role="presentation"
      >
        <defs>
          <marker
            id={`ah-${label}`}
            viewBox="0 0 10 10"
            refX="9"
            refY="5"
            markerWidth="7"
            markerHeight="7"
            orient="auto"
          >
            <path d="M0 0L10 5L0 10z" fill={LINE} />
          </marker>
        </defs>
        {children}
      </svg>
    </div>
  );
}

function Node({
  x,
  y,
  w = 220,
  title,
  sub,
  tone,
  dashed = false,
}: {
  x: number;
  y: number;
  w?: number;
  title: string;
  sub: string;
  tone?: "gateway";
  dashed?: boolean;
}) {
  return (
    <g>
      <rect
        x={x}
        y={y}
        width={w}
        height={60}
        rx={10}
        fill={tone === "gateway" ? withAlpha(C.primary, 0.12) : "none"}
        stroke={tone === "gateway" ? C.primary : C.borderLight}
        strokeDasharray={dashed ? "5 5" : undefined}
      />
      <text
        x={x + 18}
        y={y + 26}
        fill={C.text}
        fontFamily={FONT_SANS}
        fontSize="14"
        fontWeight="600"
      >
        {title}
      </text>
      <text
        x={x + 18}
        y={y + 45}
        fill={MUTED}
        fontFamily={FONT_MONO}
        fontSize="12"
      >
        {sub}
      </text>
    </g>
  );
}

function Label({
  x,
  y,
  children,
  color = MUTED,
  anchor = "start",
}: {
  x: number;
  y: number;
  children: ReactNode;
  color?: string;
  anchor?: "start" | "middle" | "end";
}) {
  return (
    <text
      x={x}
      y={y}
      fill={color}
      fontFamily={FONT_MONO}
      fontSize="12"
      textAnchor={anchor}
    >
      {children}
    </text>
  );
}

function Edge({ x, label }: { x: number; label: string }) {
  return (
    <g>
      <line
        x1={x}
        y1={20}
        x2={x}
        y2={320}
        stroke={EDGE}
        strokeDasharray="2 6"
      />
      <Label x={x + 8} y={330} color={EDGE}>
        {label}
      </Label>
    </g>
  );
}

function ConnectDiagram() {
  const locale = useLocale();
  const ways: [string, string][] = [
    ["OpenSSH, PuTTY", "ssh · scp · sftp"],
    [
      m.product_diagram_browser({}, { locale }),
      m.product_diagram_web_terminal({}, { locale }),
    ],
    [m.product_diagram_tools({}, { locale }), "ssh -L · ssh -D"],
    [
      m.product_diagram_link({}, { locale }),
      m.product_diagram_url({}, { locale }),
    ],
  ];
  return (
    <Frame label="connect">
      {ways.map(([t, s], i) => (
        <g key={t}>
          <Node x={0} y={10 + i * 80} title={t} sub={s} />
          <path
            d={`M220 ${40 + i * 80} C 310 ${40 + i * 80}, 320 170, 410 170`}
            fill="none"
            stroke={LINE}
            markerEnd={i === 1 ? "url(#ah-connect)" : undefined}
          />
        </g>
      ))}
      <Node
        x={414}
        y={140}
        title="ShellHub"
        sub={m.product_diagram_gateway_sub({}, { locale })}
        tone="gateway"
      />
      <line
        x1={634}
        y1={170}
        x2={830}
        y2={170}
        stroke={MUTED}
        strokeDasharray="5 5"
      />
      <Label x={648} y={160}>
        {m.product_diagram_one_connection({}, { locale })}
      </Label>
      <Label x={648} y={192}>
        {m.product_diagram_dialed_out({}, { locale })}
      </Label>
      <Edge x={770} label={m.product_diagram_edge({}, { locale })} />
      <Node
        x={850}
        y={140}
        w={230}
        title="gw-plant-02"
        sub={m.product_diagram_agent({}, { locale })}
      />
      <line
        x1={965}
        y1={200}
        x2={965}
        y2={250}
        stroke={MUTED}
        strokeDasharray="3 4"
      />
      <Node
        x={880}
        y={250}
        w={170}
        title={m.product_diagram_inverter({}, { locale })}
        sub={m.product_diagram_no_agent({}, { locale })}
        dashed
      />
    </Frame>
  );
}

/**
 * FeatureDiagram draws the Connect group's line diagram under its heading on the product page.
 * The diagram repeats what the cards say, so it is hidden from assistive technology.
 */
export function FeatureDiagram() {
  return <ConnectDiagram />;
}

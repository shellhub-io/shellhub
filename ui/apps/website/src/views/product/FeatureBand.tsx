import { cn } from "@shellhub/design-system/cn";
import { FONT_MONO } from "@shellhub/design-system/constants";
import type { ComponentType, ReactNode, SVGProps } from "react";
import IconClaude from "~icons/simple-icons/claude";
import IconCursor from "~icons/simple-icons/cursor";
import IconGemini from "~icons/simple-icons/googlegemini";
import IconOpenai from "~icons/simple-icons/openai";
import { IconTile } from "@/components/IconTile";
import { PageSection } from "@/components/PageBlocks";
import { withAlpha } from "@/lib/color";
import { C, FONT_SANS } from "@/lib/palette";
import type { FeatureGroup, Illustration } from "./features";
import { SessionReplay } from "./SessionReplay";

const MCP_AGENTS: [string, ComponentType<SVGProps<SVGSVGElement>>][] = [
  ["Claude Code", IconClaude],
  ["Codex", IconOpenai],
  ["Cursor", IconCursor],
  ["Gemini CLI", IconGemini],
];
const MCP_DEVICES: [string, string][] = [
  ["gw-plant-02", "production"],
  ["line-plc-22", "production"],
  ["kiosk-mx-07", "retail"],
];

function McpDiagram() {
  const line = C.primaryLight;
  const muted = C.textMuted;
  return (
    <svg
      viewBox="0 0 640 320"
      className="block h-auto w-full"
      aria-hidden="true"
      role="presentation"
    >
      <defs>
        <marker
          id="ah-mcp"
          viewBox="0 0 10 10"
          refX="9"
          refY="5"
          markerWidth="7"
          markerHeight="7"
          orient="auto"
        >
          <path d="M0 0L10 5L0 10z" fill={line} />
        </marker>
      </defs>
      {MCP_AGENTS.map(([a, Logo], i) => {
        const y = 22 + i * 74;
        return (
          <g key={a}>
            <rect
              x={0}
              y={y}
              width={150}
              height={48}
              rx={10}
              fill="none"
              stroke={C.borderLight}
            />
            <Logo x={14} y={y + 14} width={20} height={20} color={C.text} />
            <text
              x={44}
              y={y + 29}
              fill={C.text}
              fontFamily={FONT_SANS}
              fontSize="14"
              fontWeight="600"
            >
              {a}
            </text>
            <path
              d={`M150 ${y + 24} C 200 ${y + 24}, 200 160, 244 160`}
              fill="none"
              stroke={line}
              markerEnd={i === 1 ? "url(#ah-mcp)" : undefined}
            />
          </g>
        );
      })}
      <rect
        x={248}
        y={124}
        width={150}
        height={72}
        rx={10}
        fill={withAlpha(C.primary, 0.12)}
        stroke={C.primary}
      />
      <text
        x={266}
        y={152}
        fill={C.text}
        fontFamily={FONT_SANS}
        fontSize="14"
        fontWeight="600"
      >
        ShellHub
      </text>
      <text x={266} y={170} fill={muted} fontFamily={FONT_MONO} fontSize="12">
        /mcp
      </text>
      <text x={266} y={186} fill={muted} fontFamily={FONT_MONO} fontSize="12">
        API key · role
      </text>
      {MCP_DEVICES.map(([d, t], i) => {
        const y = 52 + i * 82;
        return (
          <g key={d}>
            <path
              d={`M398 160 C 440 160, 440 ${y + 28}, 476 ${y + 28}`}
              fill="none"
              stroke={muted}
              strokeDasharray="4 4"
            />
            <rect
              x={478}
              y={y}
              width={162}
              height={56}
              rx={10}
              fill="none"
              stroke={C.borderLight}
            />
            <circle cx={494} cy={y + 22} r={3.5} fill={C.green} />
            <text
              x={506}
              y={y + 26}
              fill={C.text}
              fontFamily={FONT_MONO}
              fontSize="13"
            >
              {d}
            </text>
            <text
              x={494}
              y={y + 44}
              fill={muted}
              fontFamily={FONT_MONO}
              fontSize="11"
            >
              tag {t}
            </text>
          </g>
        );
      })}
    </svg>
  );
}

const ILLUSTRATIONS: Record<Illustration, () => ReactNode> = {
  "session-replay": SessionReplay,
  mcp: McpDiagram,
};

/**
 * A feature group drawn as a band: the first card wide, its text and facts beside its
 * illustration, and the remaining cards two across below it.
 */
export function FeatureBand({
  group,
  surface = false,
}: {
  group: Extract<FeatureGroup, { layout: "band" }>;
  surface?: boolean;
}) {
  const { section } = group;
  return (
    <PageSection
      eyebrow={section.eyebrow}
      title={section.title}
      lead={section.lead}
      surface={surface}
    >
      <div className="mt-12 grid gap-4 md:grid-cols-2">
        {section.cards.map((c, i) => {
          const Art = c.illustration && ILLUSTRATIONS[c.illustration];
          const facts = c.facts;
          const lead = i === 0;
          const text = (
            <>
              <IconTile icon={c.icon} />
              <h3
                className={cn(
                  "mt-5 font-semibold tracking-[-0.02em]",
                  lead ? "text-2xl" : "text-lg",
                )}
              >
                {c.title}
              </h3>
              <p
                className={cn(
                  "mt-1.5 leading-relaxed text-text-secondary",
                  lead ? "text-[16px]" : "text-[15px]",
                )}
              >
                {c.body}
              </p>
            </>
          );
          if (lead) {
            return (
              <div
                key={c.title}
                className={cn(
                  "grid gap-10 rounded-2xl border border-primary/30 bg-card p-7 md:col-span-2 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.25fr)] lg:p-10",
                  facts ? "items-start" : "items-center",
                )}
              >
                <div>
                  {text}
                  {facts && (
                    <ul className="mt-6 grid gap-2.5 text-[15px] leading-relaxed text-text-secondary">
                      {facts.map((f) => (
                        <li key={f} className="flex gap-3">
                          <span
                            aria-hidden="true"
                            className="mt-[0.65em] h-1.5 w-1.5 shrink-0 rounded-full bg-primary"
                          />
                          {f}
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
                {Art && (
                  <div className="rounded-xl border border-border bg-background p-5">
                    <Art />
                  </div>
                )}
              </div>
            );
          }
          return (
            <div
              key={c.title}
              className="flex flex-col rounded-2xl border border-border bg-card p-7"
            >
              {text}
            </div>
          );
        })}
      </div>
    </PageSection>
  );
}

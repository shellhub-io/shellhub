import type { CSSProperties } from "react";
import {
  ansiColor,
  type AnsiColorName,
  type TerminalThemeColors,
} from "@/stores/terminalThemeStore";

const LEAST_CONTRAST = 2;

function luminance(hex: string): number | undefined {
  const digits = /^#([0-9a-f]{6})/i.exec(hex)?.[1];
  if (!digits) return undefined;
  const [red, green, blue] = [0, 2, 4].map((at) => {
    const channel = parseInt(digits.slice(at, at + 2), 16) / 255;
    return channel <= 0.03928
      ? channel / 12.92
      : ((channel + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
}

function shows(color: string, on: string): boolean {
  const front = luminance(color);
  const back = luminance(on);
  if (front === undefined || back === undefined) return true;
  const [darker, lighter] = front < back ? [front, back] : [back, front];
  return (lighter + 0.05) / (darker + 0.05) >= LEAST_CONTRAST;
}

/**
 * The terminal theme's colours as CSS variables, for what the friendly interface draws as part of a
 * terminal. Set them on the outermost element; CAST and CAST_CHIP read them. Every colour is one of
 * the theme's palette: its plain green, yellow and red, or the bright one where the plain one would
 * vanish into the background, or its text colour where both would.
 */
export function castStyle(colors: TerminalThemeColors): CSSProperties {
  const pick = (...names: AnsiColorName[]) =>
    names
      .map((name) => ansiColor(colors, name))
      .find((color) => shows(color, colors.background)) ?? colors.foreground;
  return {
    "--cast-paper": colors.background,
    "--cast-ink": colors.foreground,
    "--cast-user": pick("green", "brightGreen"),
    "--cast-wait": pick("yellow", "brightYellow"),
    "--cast-alarm": pick("red", "brightRed"),
  } as CSSProperties;
}

/** The terminal's own background and text. */
export const CAST = "bg-[var(--cast-paper)] text-[var(--cast-ink)]";

/** A label over a terminal, in a tone of its text that stays legible on any theme. */
export const CAST_CHIP =
  "bg-[color-mix(in_srgb,var(--cast-ink)_18%,var(--cast-paper))] text-[var(--cast-ink)]";

/** A CAST_CHIP that can be pressed. */
export const CAST_BUTTON = `${CAST_CHIP} transition-colors hover:bg-[var(--cast-ink)] hover:text-[var(--cast-paper)]`;

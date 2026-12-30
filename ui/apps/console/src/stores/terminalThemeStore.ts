import { create } from "zustand";
import { useInterfaceStore } from "./interfaceStore";

/**
 * An xterm colour scheme. Background and foreground are required; the sixteen ANSI colours are
 * optional and fall back to xterm's own, so a theme can set only what it means to change.
 */
export interface TerminalThemeColors {
  background: string;
  foreground: string;
  cursor?: string;
  cursorAccent?: string;
  selectionBackground?: string;
  selectionForeground?: string;
  black?: string;
  red?: string;
  green?: string;
  yellow?: string;
  blue?: string;
  magenta?: string;
  cyan?: string;
  white?: string;
  brightBlack?: string;
  brightRed?: string;
  brightGreen?: string;
  brightYellow?: string;
  brightBlue?: string;
  brightMagenta?: string;
  brightCyan?: string;
  brightWhite?: string;
}

const XTERM_ANSI = [
  ["black", "#2e3436"],
  ["red", "#cc0000"],
  ["green", "#4e9a06"],
  ["yellow", "#c4a000"],
  ["blue", "#3465a4"],
  ["magenta", "#75507b"],
  ["cyan", "#06989a"],
  ["white", "#d3d7cf"],
  ["brightBlack", "#555753"],
  ["brightRed", "#ef2929"],
  ["brightGreen", "#8ae234"],
  ["brightYellow", "#fce94f"],
  ["brightBlue", "#729fcf"],
  ["brightMagenta", "#ad7fa8"],
  ["brightCyan", "#34e2e2"],
  ["brightWhite", "#eeeeec"],
] as const satisfies readonly (readonly [keyof TerminalThemeColors, string])[];

/**
 * The sixteen ANSI colours a theme paints with, in order from black to bright white, each one the
 * theme's own or, where the theme leaves it out, xterm's default. It is the palette the terminal
 * ends up with, for anything that draws terminal output without xterm, such as the session player.
 */
export function ansiPalette(colors: TerminalThemeColors): string[] {
  return XTERM_ANSI.map(([key, fallback]) => colors[key] ?? fallback);
}

/**
 * The name of one of the sixteen ANSI colours, as a theme file keys it.
 */
export type AnsiColorName = (typeof XTERM_ANSI)[number][0];

/**
 * One of the sixteen ANSI colours by name, as the terminal ends up with it: the theme's own or
 * xterm's default where the theme leaves it out.
 */
export function ansiColor(
  colors: TerminalThemeColors,
  name: AnsiColorName,
): string {
  const fallback = XTERM_ANSI.find(([key]) => key === name)?.[1] ?? "";
  return colors[name] ?? fallback;
}

/**
 * A named terminal colour scheme. dark says which side of the console's own theme it sits on, so
 * chrome drawn around the terminal can pick a border that shows against it.
 */
export interface TerminalTheme {
  name: string;
  dark: boolean;
  colors: TerminalThemeColors;
}

interface ThemeMetadata {
  name: string;
  file: string;
  dark: boolean;
}

/**
 * The fonts offered for the terminal. All monospaced, and ordered by preference — the first that
 * the system has is what a new profile gets.
 */
export const TERMINAL_FONTS = [
  "IBM Plex Mono",
  "JetBrains Mono",
  "Fira Code",
  "Source Code Pro",
  "Ubuntu Mono",
  "Inconsolata",
  "Monaco",
  "Menlo",
  "monospace",
] as const;

/**
 * One of the offered terminal fonts. Derived from the list, so the two cannot drift.
 */
export type TerminalFont = (typeof TERMINAL_FONTS)[number];

/**
 * Smallest terminal font size. Below this the glyphs stop being legible on a normal display.
 */
export const MIN_FONT_SIZE = 8;
/**
 * Largest terminal font size. Above this an 80-column terminal no longer fits the panel.
 */
export const MAX_FONT_SIZE = 24;
/**
 * The font size a new profile starts at.
 */
export const DEFAULT_FONT_SIZE = 14;

const clampFontSize = (size: number) =>
  Math.min(Math.max(size, MIN_FONT_SIZE), MAX_FONT_SIZE);

const STORAGE_KEYS = {
  theme: "terminalTheme",
  fontFamily: "terminalFontFamily",
  fontSize: "terminalFontSize",
};

const FALLBACK_THEME: TerminalTheme = {
  name: "ShellHub Dark",
  dark: true,
  colors: {
    background: "#22263A",
    foreground: "#C3CBEE",
    cursor: "#7F93F0",
    cursorAccent: "#22263A",
    selectionBackground: "#667ACC66",
    black: "#2F3449",
    red: "#F7768E",
    green: "#9ECE6A",
    yellow: "#E0AF68",
    blue: "#7F93F0",
    magenta: "#BB9AF7",
    cyan: "#7DCFFF",
    white: "#C3CBEE",
    brightBlack: "#5A628A",
    brightRed: "#FF8FA3",
    brightGreen: "#B5E48C",
    brightYellow: "#F0C27E",
    brightBlue: "#9DAFFF",
    brightMagenta: "#D1B5FF",
    brightCyan: "#A0DFFF",
    brightWhite: "#FFFFFF",
  },
};

const FRIENDLY_THEME: TerminalTheme = {
  name: "Friendly",
  dark: true,
  colors: {
    background: "#1F2C45",
    foreground: "#DCE6F2",
    cursor: "#8EA2F5",
    cursorAccent: "#1F2C45",
    selectionBackground: "#8EA2F54D",
    black: "#2B3A56",
    red: "#FF9D93",
    green: "#7FD3A0",
    yellow: "#F2C25F",
    blue: "#8EA2F5",
    magenta: "#D3A6F0",
    cyan: "#74CCD6",
    white: "#C4D0E0",
    brightBlack: "#7F90AB",
    brightRed: "#FFB8B0",
    brightGreen: "#A2E4BC",
    brightYellow: "#FFD98A",
    brightBlue: "#B3C0FF",
    brightMagenta: "#E4C4FA",
    brightCyan: "#9FE0E8",
    brightWhite: "#FFFFFF",
  },
};

const BUNDLED = [FALLBACK_THEME, FRIENDLY_THEME];

function defaultTheme(): TerminalTheme {
  return useInterfaceStore.getState().current === "friendly"
    ? FRIENDLY_THEME
    : FALLBACK_THEME;
}

async function fetchJson<T>(url: string): Promise<T> {
  const response = await fetch(url);
  if (!response.ok)
    throw new Error(`Failed to fetch ${url}: ${response.status}`);
  return (await response.json()) as T;
}

const fetchMetadata = () =>
  fetchJson<ThemeMetadata[]>("/xterm-themes/metadata.json");

async function fetchTheme(meta: ThemeMetadata): Promise<TerminalTheme> {
  const colors = await fetchJson<TerminalThemeColors>(
    `/xterm-themes/${meta.file}`,
  );
  return { name: meta.name, dark: meta.dark, colors };
}

interface TerminalThemeState {
  themes: TerminalTheme[];
  themeName: string;
  theme: TerminalTheme;
  picked: boolean;
  fontFamily: TerminalFont;
  fontSize: number;
  fontFamilyWithFallback: string;
  loaded: boolean;
  restoreTheme: () => Promise<void>;
  loadThemes: () => Promise<void>;
  setTheme: (name: string) => void;
  setFontFamily: (font: TerminalFont) => void;
  setFontSize: (size: number) => void;
}

/**
 * The terminal's appearance — theme, font and size — kept in localStorage, so it survives a
 * reload. The font, the size and the saved theme's name are read at startup; the
 * colours of a saved theme that is not bundled stay ShellHub Dark until restoreTheme fetches them, and
 * the full list for the picker waits for loadThemes. Until the user picks one, picked is false and
 * the theme is the interface's own: Friendly in the friendly one, whatever the console's scheme,
 * and ShellHub Dark in the classic one. Applies to every open terminal at once; it is a preference,
 * not per-session state.
 */
export const useTerminalThemeStore = create<TerminalThemeState>((set, get) => {
  const savedTheme = localStorage.getItem(STORAGE_KEYS.theme);
  const savedFont = localStorage.getItem(STORAGE_KEYS.fontFamily);
  const savedSize = localStorage.getItem(STORAGE_KEYS.fontSize);

  const initialTheme = savedTheme
    ? (BUNDLED.find((t) => t.name === savedTheme) ?? FALLBACK_THEME)
    : defaultTheme();
  const initialFont = (savedFont as TerminalFont) || "IBM Plex Mono";
  const parsedSize = savedSize ? parseInt(savedSize, 10) : NaN;
  const initialSize = Number.isNaN(parsedSize)
    ? DEFAULT_FONT_SIZE
    : clampFontSize(parsedSize);

  return {
    themes: BUNDLED,
    themeName: savedTheme || initialTheme.name,
    theme: initialTheme,
    picked: Boolean(savedTheme),
    fontFamily: initialFont,
    fontSize: initialSize,
    fontFamilyWithFallback: `'${initialFont}', monospace`,
    loaded: false,

    restoreTheme: async () => {
      const saved = get().themeName;
      if (get().loaded || get().theme.name === saved) return;

      const metadata = await fetchMetadata().catch(() => []);
      const meta = metadata.find((m) => m.name === saved) ?? metadata[0];
      if (!meta) return;
      const theme = await fetchTheme(meta).catch(() => null);
      if (!theme || get().loaded || get().themeName !== saved) return;
      if (theme.name !== saved)
        localStorage.setItem(STORAGE_KEYS.theme, theme.name);
      set({ theme, themeName: theme.name });
    },

    loadThemes: async () => {
      if (get().loaded) return;

      try {
        const metadata = await fetchMetadata();

        const results = await Promise.all(
          metadata.map((meta) => fetchTheme(meta).catch(() => null)),
        );

        const themes = results.filter(Boolean) as TerminalTheme[];
        if (!get().picked) {
          set({ themes, loaded: true });
          return;
        }
        const saved = get().themeName;
        const restored = get().theme.name === saved ? get().theme : undefined;
        const current =
          themes.find((t) => t.name === saved) ||
          restored ||
          themes[0] ||
          FALLBACK_THEME;
        const listed = metadata.some((meta) => meta.name === saved);
        if (!listed) localStorage.setItem(STORAGE_KEYS.theme, current.name);
        set({
          themes,
          theme: current,
          themeName: listed ? saved : current.name,
          loaded: true,
        });
      } catch {
        set({ loaded: true });
      }
    },

    setTheme: (name) => {
      const found = get().themes.find((t) => t.name === name);
      if (found) {
        localStorage.setItem(STORAGE_KEYS.theme, name);
        set({ themeName: name, theme: found, picked: true });
      }
    },

    setFontFamily: (font) => {
      localStorage.setItem(STORAGE_KEYS.fontFamily, font);
      set({ fontFamily: font, fontFamilyWithFallback: `'${font}', monospace` });
    },

    setFontSize: (size) => {
      const clamped = clampFontSize(size);
      localStorage.setItem(STORAGE_KEYS.fontSize, clamped.toString());
      set({ fontSize: clamped });
    },
  };
});

function followInterface() {
  const { picked, theme } = useTerminalThemeStore.getState();
  const next = defaultTheme();
  if (picked || theme === next) return;
  useTerminalThemeStore.setState({ theme: next, themeName: next.name });
}

useInterfaceStore.subscribe(followInterface);

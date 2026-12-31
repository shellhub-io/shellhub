import {
  ansiColor,
  useTerminalThemeStore,
  type AnsiColorName,
} from "@/stores/terminalThemeStore";

/**
 * The user's terminal theme as an inline style, and its named colours.
 */
export function useTerminalLook() {
  const colors = useTerminalThemeStore((st) => st.theme.colors);
  const fontFamily = useTerminalThemeStore((st) => st.fontFamilyWithFallback);
  const fontSize = useTerminalThemeStore((st) => st.fontSize);
  return {
    style: {
      background: colors.background,
      color: colors.foreground,
      fontFamily,
      fontSize,
    },
    ansi: (name: AnsiColorName) => ansiColor(colors, name),
  };
}

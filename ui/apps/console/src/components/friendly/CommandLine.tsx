import { cn } from "@shellhub/design-system/cn";
import CopyButton from "@/components/common/CopyButton";
import { useTerminalThemeStore } from "@/stores/terminalThemeStore";
import { CAST, CAST_BUTTON, castStyle } from "./cast";

/**
 * A command to copy, as one block with its copy button. terminal draws it as a line of a terminal, in
 * the user's own terminal colours, for a command that is the point of the page.
 */
export default function CommandLine({
  command,
  terminal = false,
}: {
  command: string;
  terminal?: boolean;
}) {
  const colors = useTerminalThemeStore((s) => s.theme.colors);

  return (
    <div
      style={terminal ? castStyle(colors) : undefined}
      className={cn(
        "flex flex-wrap items-center gap-3 rounded-xl pr-3",
        terminal
          ? `border border-border py-5 pl-5 ${CAST}`
          : "bg-card py-3 pl-4 text-text-primary",
      )}
    >
      <code className="min-w-0 flex-1 basis-full break-words font-mono text-sm [overflow-wrap:anywhere] sm:basis-0">
        {terminal && (
          <span
            aria-hidden="true"
            className="select-none text-[var(--cast-user)]"
          >
            ${" "}
          </span>
        )}
        {command}
      </code>
      <CopyButton
        text={command}
        showLabel
        className={
          terminal
            ? `border-transparent hover:border-transparent [&_svg]:text-current ${CAST_BUTTON}`
            : undefined
        }
      />
    </div>
  );
}

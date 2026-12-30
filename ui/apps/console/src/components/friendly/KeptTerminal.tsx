import { useState, type ReactNode } from "react";
import TakeOverDialog from "@/components/commandPalette/TakeOverDialog";
import {
  useResumeTerminal,
  type KeptTerminal as Kept,
} from "@/hooks/useResumeTerminal";
import { formatRelative } from "@/utils/date";

/**
 * A terminal left running on the server, drawn by children, which get what to call to come back to
 * it and a line on where it was left. Coming back asks first when another browser has it open.
 */
export default function KeptTerminal({
  terminal,
  children,
}: {
  terminal: Kept;
  children: (comeBack: () => void, whereabouts: string) => ReactNode;
}) {
  const { resume } = useResumeTerminal();
  const [asking, setAsking] = useState(false);

  return (
    <>
      {children(
        () => {
          if (terminal.attached) setAsking(true);
          else void resume(terminal);
        },
        terminal.attached
          ? `Open in another browser as ${terminal.username}`
          : `Left open as ${terminal.username} ${formatRelative(terminal.detached_at ?? undefined)}`,
      )}
      <TakeOverDialog
        open={asking}
        onClose={() => setAsking(false)}
        onConfirm={async () => {
          await resume(terminal);
          setAsking(false);
        }}
      />
    </>
  );
}

import { CommandLineIcon } from "@heroicons/react/24/outline";
import ConfirmDialog from "@/components/common/ConfirmDialog";

/**
 * Asks before a terminal another browser is attached to is brought into this one, which detaches it
 * there.
 */
export default function TakeOverDialog({
  open,
  onClose,
  onConfirm,
}: {
  open: boolean;
  onClose: () => void;
  onConfirm: () => Promise<void>;
}) {
  return (
    <ConfirmDialog
      open={open}
      onClose={onClose}
      onConfirm={onConfirm}
      icon={<CommandLineIcon className="w-5 h-5" />}
      title="Take over this terminal?"
      description="Another browser is attached to it. It will be detached and told the terminal was opened somewhere else."
      confirmLabel="Take over"
      variant="warning"
    />
  );
}

import { useId } from "react";
import StepperField from "@/components/common/fields/StepperField";
import SettingsField from "@/components/settings/SettingsField";
import SettingsSection from "@/components/settings/SettingsSection";
import {
  MAX_ACTIVE_TERMINALS,
  MIN_ACTIVE_TERMINALS,
  useActiveTerminalsStore,
} from "@/stores/activeTerminalsStore";
import { useFriendly } from "@/stores/interfaceStore";
import TerminalSettingsPreview from "./TerminalSettingsPreview";

/**
 * How every terminal looks in this browser, its theme, font and size, and how the session player
 * shows its controls. A choice shows at once in the preview beside it. The friendly interface, the
 * only one that lists the active terminals, also sets here how many.
 */
export default function TerminalPreferences() {
  const friendly = useFriendly();
  const limit = useActiveTerminalsStore((s) => s.limit);
  const setLimit = useActiveTerminalsStore((s) => s.setLimit);
  const limitId = useId();

  return (
    <SettingsSection
      wide
      fill
      title="Terminal"
      description="The theme and font of every terminal, and how the session player shows its controls."
    >
      {friendly && (
        <SettingsField
          title="Active terminals"
          description="How many the sidebar and Home list. The rest are one click away."
        >
          <StepperField
            id={limitId}
            size="sm"
            label="Active terminals to list"
            value={limit}
            onChange={setLimit}
            min={MIN_ACTIVE_TERMINALS}
            max={MAX_ACTIVE_TERMINALS}
            className="w-32"
          />
        </SettingsField>
      )}
      <TerminalSettingsPreview />
    </SettingsSection>
  );
}

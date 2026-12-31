import { ROLES, type AssignableRole } from "@/pages/team/helpers";
import Choices from "./Choices";
import { roleWords } from "./roleWords";

/**
 * Picks one of the roles that can be given, as chips, saying under them what the picked one lets its
 * holder do, in the words the team page uses.
 */
export default function RolePicker({
  value,
  onChange,
}: {
  value: AssignableRole;
  onChange: (role: AssignableRole) => void;
}) {
  return (
    <div className="[&_.friendly-chip]:!px-3">
      <Choices
        choices={ROLES.map((role) => ({
          value: role,
          label: roleWords(role).name,
        }))}
        isPicked={(role) => role === value}
        onPick={onChange}
      />
      <p className="mt-2 text-sm text-text-secondary">
        {roleWords(value).can}.
      </p>
    </div>
  );
}

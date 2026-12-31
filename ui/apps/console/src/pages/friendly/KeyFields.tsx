import { useId } from "react";
import RolePicker from "@/components/friendly/RolePicker";
import type { AssignableRole } from "@/pages/team/helpers";
import { KEY_NAME_MAX_LENGTH } from "@/utils/validation";

/**
 * The name and role of an API key, as the dialogs that make and edit one ask for them.
 */
export default function KeyFields({
  name,
  onNameChange,
  role,
  onRoleChange,
}: {
  name: string;
  onNameChange: (name: string) => void;
  role: AssignableRole;
  onRoleChange: (role: AssignableRole) => void;
}) {
  const id = useId();

  return (
    <>
      <label htmlFor={id} className="mt-5 block font-medium text-text-primary">
        Name
      </label>
      <input
        id={id}
        data-autofocus
        value={name}
        onChange={(event) => onNameChange(event.target.value)}
        maxLength={KEY_NAME_MAX_LENGTH}
        aria-describedby={`${id}-hint`}
        placeholder="ci-deploy"
        autoComplete="off"
        spellCheck={false}
        className="friendly-input mt-1.5 w-full"
      />
      <p id={`${id}-hint`} className="mt-1.5 text-sm text-text-muted">
        3 to 20 letters, numbers, - or _.
      </p>
      <p className="mb-2 mt-5 font-medium text-text-primary">As</p>
      <RolePicker value={role} onChange={onRoleChange} />
    </>
  );
}

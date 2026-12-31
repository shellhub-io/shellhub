import { roleWords } from "./roleWords";

/**
 * A role in a list: its name, and under it what it lets its holder do. A role this build does not
 * know shows its name alone.
 */
export default function RoleSummary({ role }: { role: string }) {
  const { name, can } = roleWords(role);
  return (
    <>
      <p className="font-medium text-text-primary">{name}</p>
      {can && <p className="text-pretty text-sm text-text-muted">{can}</p>}
    </>
  );
}

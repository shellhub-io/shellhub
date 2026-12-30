import type { ReactNode } from "react";
import RestrictedAction from "@/components/common/RestrictedAction";
import type { Permission } from "@/utils/permission";

/**
 * One action on a row. label names it alone and name says on what, so a screen reader can tell the
 * rows apart. main shows the label as text; the others are an icon with the label as its tooltip.
 */
export interface RowAction {
  label: string;
  name: string;
  icon: ReactNode;
  onSelect: () => void;
  permission?: Permission;
  main?: boolean;
  danger?: boolean;
}

/**
 * The actions of a StatementRow, side by side in the order given. One the member may not take
 * stays visible and disabled.
 */
export default function RowActions({ actions }: { actions: RowAction[] }) {
  return (
    <div className="flex items-center gap-1">
      {actions.map(
        ({ label, name, icon, onSelect, permission, main, danger }) => (
          <RestrictedAction key={label} permission={permission}>
            <button
              type="button"
              aria-label={`${label} ${name}`}
              title={main ? undefined : label}
              onClick={onSelect}
              data-danger={danger || undefined}
              className={main ? "friendly-button" : "friendly-icon"}
            >
              {main ? label : icon}
            </button>
          </RestrictedAction>
        ),
      )}
    </div>
  );
}

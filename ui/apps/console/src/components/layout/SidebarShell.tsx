import { cn } from "@shellhub/design-system/cn";
import { useRef, type ReactNode } from "react";
import { NavLink } from "react-router-dom";
import { useEscapeKey } from "@/hooks/useEscapeKey";
import { useFocusTrap } from "@/hooks/useFocusTrap";
import LogoMark from "./LogoMark";
import type { NavItem } from "./navSections";

const navBase =
  "flex items-center gap-3 h-[38px] px-3 rounded-md text-[13px] font-medium whitespace-nowrap [&>svg]:shrink-0 focus-visible:relative focus-visible:z-raised";
const navActive = "bg-primary/10 text-primary border border-primary/20";
const navIdle =
  "text-text-secondary hover:text-text-primary hover:bg-hover-subtle border border-transparent";
/**
 * Added to an admin nav item that someone who is not an instance admin may not open. It dims
 * and blocks the pointer, but the item stays in place.
 */
export const navDisabled = "text-text-muted/50 cursor-not-allowed";
const navIcon = "w-[18px] h-[18px]";

/**
 * The sidebar's width folded to a rail, in pixels. The sidebar draws itself at this width and the
 * layout reserves and offsets by it, so every one of them reads it from here.
 */
export const SIDEBAR_RAIL_PX = 60;

/**
 * The expanded sidebar's width in pixels, read the same way as SIDEBAR_RAIL_PX.
 */
export const SIDEBAR_EXPANDED_PX = 220;

interface NavItemLinkProps {
  item: NavItem;
  expanded: boolean;
  onClick?: () => void;
  badge?: ReactNode;
}

/**
 * One navigation link. Collapsed, the label fades out but stays in the accessibility tree, so a
 * collapsed sidebar is still navigable by screen reader. The icon keeps one position in both
 * states, which the rail's width centres, so folding moves nothing but the label.
 */
export function NavItemLink({
  item,
  expanded,
  onClick,
  badge,
}: NavItemLinkProps) {
  const label = (
    <span
      className={cn(
        "flex-1 min-w-0 truncate transition-opacity duration-200",
        expanded ? "opacity-100" : "opacity-0",
      )}
    >
      {item.label}
    </span>
  );

  return (
    <NavLink
      to={item.to}
      end={item.end}
      title={expanded ? undefined : item.label}
      onClick={onClick}
      className={({ isActive }) =>
        cn(
          navBase,
          "transition-all duration-150",
          isActive ? navActive : navIdle,
        )
      }
    >
      <item.icon className={navIcon} />
      {label}
      {expanded && badge}
    </NavLink>
  );
}

interface SidebarMobileDrawerProps {
  open: boolean;
  onClose: () => void;
  children: ReactNode;
}

/**
 * The sidebar as a drawer, for viewports too narrow to hold it open. While open it takes focus and
 * keeps Tab inside it, so the page behind cannot be tabbed into. Escape and a click on the backdrop
 * call onClose; on close it gives focus back to the element that held it.
 */
export function SidebarMobileDrawer({
  open,
  onClose,
  children,
}: SidebarMobileDrawerProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  useEscapeKey(onClose, open, containerRef);
  useFocusTrap(containerRef, open);

  return (
    <div
      // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- the panel stays mounted under inert so it can animate in and out, which showModal() and close() would fight
      role="dialog"
      aria-modal={open}
      aria-label="Navigation menu"
      className={cn(
        "fixed inset-0 z-drawer-backdrop",
        !open && "pointer-events-none",
      )}
      ref={containerRef}
      {...(!open && { inert: true })}
    >
      <div
        className={cn(
          "absolute inset-0 bg-black/40 transition-opacity duration-200",
          open ? "opacity-100" : "opacity-0",
        )}
        onClick={onClose}
        aria-hidden="true"
      />
      <div
        style={{ width: SIDEBAR_EXPANDED_PX }}
        className={cn(
          "fixed inset-y-0 z-drawer transition-transform duration-200 ease-in-out",
          "left-0 border-r border-border",
          open ? "translate-x-0" : "-translate-x-full",
        )}
      >
        {children}
      </div>
    </div>
  );
}

interface SidebarShellProps {
  expanded: boolean;
  covered?: boolean;
  onNavigate?: () => void;
  ariaLabel?: string;
  logoHref: string;
  account?: ReactNode;
  children?: ReactNode;
}

/**
 * The frame the sidebars are built in, on the page background with the logo on top. children are
 * the links and account the menu at the foot; both are optional, and without them the shell is
 * the logo alone, which is all the admin console keeps. The logo leads to logoHref and calls
 * onNavigate, which the caller passes to its links as well, so both do what navigating from the
 * sidebar does even when the path does not change. covered says the page frame has slid over it,
 * which leaves only the logo showing: the links and the account menu fade out and leave the tab
 * order. ariaLabel names the links, so it goes with children.
 */
export default function SidebarShell({
  expanded,
  covered = false,
  onNavigate,
  ariaLabel,
  logoHref,
  account,
  children,
}: SidebarShellProps) {
  return (
    <aside
      style={{ width: expanded ? SIDEBAR_EXPANDED_PX : SIDEBAR_RAIL_PX }}
      className="flex flex-col h-full shrink-0 bg-background transition-all duration-200 ease-in-out overflow-hidden"
    >
      <div
        data-tauri-drag-region
        className="flex items-end h-12 pl-[12.7px] pb-[5px]"
      >
        <NavLink to={logoHref} onClick={onNavigate} aria-label="ShellHub">
          <LogoMark full={expanded} />
        </NavLink>
      </div>

      {children ? (
        <nav
          aria-label={ariaLabel}
          inert={covered}
          className={cn(
            "flex-1 -mt-1 px-2 pt-1 pb-2 overflow-y-auto transition-opacity duration-200",
            covered && "opacity-0",
          )}
        >
          {children}
        </nav>
      ) : (
        <div className="flex-1" />
      )}

      <div
        inert={covered}
        className={cn(
          "min-h-14 px-2 py-2 flex items-center transition-opacity duration-200",
          covered && "opacity-0",
        )}
      >
        <div className="min-w-0 flex-1">{account}</div>
      </div>
    </aside>
  );
}

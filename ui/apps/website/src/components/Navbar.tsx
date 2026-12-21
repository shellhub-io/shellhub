import {
  ArrowTopRightOnSquareIcon,
  ChevronDownIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Dropdown } from "@shellhub/design-system/primitives";
import { useState } from "react";
import { NavAnchor } from "@/components/NavAnchor";
import { useCurrentPath } from "@/components/useCurrentPath";
import { useLocale } from "@/components/useLocale";
import { isExternal } from "@/links";
import { m } from "@/paraglide/messages";
import { navEntries, type DropdownItem } from "./navData";

interface DropdownGroupProps {
  label: string;
  items: DropdownItem[];
  overview?: DropdownItem;
}

function ItemLink({
  item,
  className,
  onClick,
}: {
  item: DropdownItem;
  className?: string;
  onClick?: () => void;
}) {
  const classes = cn(
    "group flex items-center gap-3 rounded-xl px-2.5 py-2.5 transition-colors hover:bg-hover-medium",
    className,
  );

  const content = (
    <>
      <div className="mt-0.5 flex size-8 items-center justify-center rounded-lg border border-white/[.07] bg-white/5 transition-colors group-hover:border-white/15">
        {item.icon}
      </div>
      <div>
        <span className="text-[13px] font-medium text-text-primary">
          {item.label}
        </span>
        <p className="text-[11px] text-text-muted">{item.desc}</p>
      </div>
    </>
  );

  return (
    <NavAnchor href={item.href} className={classes} onClick={onClick}>
      {content}
      {isExternal(item.href) && (
        <ArrowTopRightOnSquareIcon className="ml-auto size-4 text-text-muted group-hover:text-text-primary" />
      )}
    </NavAnchor>
  );
}

function DesktopDropdown({ label, items, overview }: DropdownGroupProps) {
  const [open, setOpen] = useState(false);

  return (
    <Dropdown
      mode="content"
      portal
      placement="bottom-start"
      open={open}
      onOpenChange={setOpen}
    >
      <Dropdown.Trigger>
        <button
          type="button"
          className={cn(
            "flex items-center gap-1 rounded-lg px-3 py-1.5 text-[13.5px] font-medium transition-colors hover:text-text-primary",
            open ? "bg-hover-strong text-text-primary" : "text-text-secondary",
          )}
        >
          {label}
          <ChevronDownIcon
            className={cn("size-3 transition-transform", open && "rotate-180")}
            aria-hidden="true"
          />
        </button>
      </Dropdown.Trigger>

      <Dropdown.Panel className="flex overflow-hidden bg-background/70 p-0 shadow-2xl backdrop-blur-md">
        <div className={cn("p-1.5", items.length > 4 ? "w-[40rem]" : "w-80")}>
          {overview && (
            <div className="mb-1 border-b border-white/10 pb-1">
              <ItemLink item={overview} onClick={() => setOpen(false)} />
            </div>
          )}
          <div className={cn(items.length > 4 && "grid grid-cols-2 gap-x-1")}>
            {items.map((item) => (
              <ItemLink
                key={item.label}
                item={item}
                onClick={() => setOpen(false)}
              />
            ))}
          </div>
        </div>
      </Dropdown.Panel>
    </Dropdown>
  );
}

/**
 * A collapsible group inside the mobile menu. onNavigate is called after a child link is taken,
 * which is how the sheet closes when the link is an anchor on the same page and nothing reloads.
 */
export function MobileDropdown({
  label,
  items,
  overview,
  onNavigate,
}: DropdownGroupProps & { onNavigate?: () => void }) {
  const [open, setOpen] = useState(false);

  return (
    <div>
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="flex w-full items-center justify-between rounded-lg px-3 py-2 text-[13px] font-medium text-text-secondary"
      >
        {label}
        <ChevronDownIcon
          className={cn("size-3 transition-transform", open && "rotate-180")}
          aria-hidden="true"
        />
      </button>

      {open && (
        <div className="mb-1 ml-2 mt-1 space-y-0.5 border-l border-border pl-2">
          {overview && (
            <ItemLink
              item={overview}
              className="px-3 py-2"
              onClick={onNavigate}
            />
          )}
          {items.map((item) => (
            <ItemLink
              key={item.label}
              item={item}
              className="px-3 py-2"
              onClick={onNavigate}
            />
          ))}
        </div>
      )}
    </div>
  );
}

/**
 * Navbar is the desktop navigation. A plain link whose href is the current path is marked as the
 * current page; a dropdown is never marked, so on /product and /use-cases nothing is. Hidden below
 * the lg breakpoint, where SiteHeader shows the mobile menu instead; both render from the same
 * navEntries, so a link is added in one place.
 */
export function Navbar() {
  const current = useCurrentPath();
  const locale = useLocale();
  return (
    <nav
      aria-label={m.nav_main({}, { locale })}
      className="hidden items-center gap-0.5 lg:flex"
    >
      {navEntries(locale).map((entry) =>
        entry.kind === "link" ? (
          <NavAnchor
            key={entry.label}
            href={entry.href}
            aria-current={current === entry.href ? "page" : undefined}
            className={cn(
              "rounded-lg px-3 py-1.5 text-[13.5px] font-medium transition-colors hover:text-text-primary",
              current === entry.href
                ? "bg-hover-strong text-text-primary"
                : "text-text-secondary",
            )}
          >
            {entry.label}
          </NavAnchor>
        ) : (
          <DesktopDropdown
            key={entry.label}
            label={entry.label}
            items={entry.items}
            overview={entry.overview}
          />
        ),
      )}
    </nav>
  );
}

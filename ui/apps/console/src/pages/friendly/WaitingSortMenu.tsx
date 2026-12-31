import {
  ArrowsUpDownIcon,
  CheckIcon,
  ChevronDownIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Dropdown } from "@shellhub/design-system/primitives";
import { useState } from "react";
import type { WaitingSort } from "@/components/friendly/useWaitingDevices";
import { TOOLBAR_CONTROL } from "@/pages/devices/toolbar";

const LABELS: [WaitingSort, string][] = [
  ["newest", "Newest first"],
  ["oldest", "Oldest first"],
  ["name", "By name"],
];

/**
 * The menu that orders the waiting devices, showing the order in use.
 */
export default function WaitingSortMenu({
  sort,
  onChange,
}: {
  sort: WaitingSort;
  onChange: (sort: WaitingSort) => void;
}) {
  const [open, setOpen] = useState(false);
  const current = LABELS.find(([value]) => value === sort)?.[1];

  return (
    <Dropdown placement="bottom-end" portal open={open} onOpenChange={setOpen}>
      <Dropdown.Trigger>
        <button
          type="button"
          aria-label={`Sort waiting devices: ${current}`}
          className={TOOLBAR_CONTROL}
        >
          <ArrowsUpDownIcon className="h-3.5 w-3.5" strokeWidth={2} />
          {current}
          <ChevronDownIcon
            className={cn("h-3 w-3 transition-transform", open && "rotate-180")}
            strokeWidth={2}
          />
        </button>
      </Dropdown.Trigger>
      <Dropdown.Panel aria-label="Sort waiting devices">
        {LABELS.map(([value, label]) => (
          <Dropdown.Item
            key={value}
            label={label}
            onSelect={() => onChange(value)}
            className="justify-between"
          >
            {label}
            {value === sort && (
              <CheckIcon className="h-4 w-4" strokeWidth={2.5} />
            )}
          </Dropdown.Item>
        ))}
      </Dropdown.Panel>
    </Dropdown>
  );
}

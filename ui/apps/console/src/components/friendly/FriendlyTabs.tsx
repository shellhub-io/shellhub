import {
  Bars3Icon,
  CommandLineIcon,
  CpuChipIcon,
  HomeIcon,
} from "@heroicons/react/24/outline";
import { Link, useLocation } from "react-router-dom";
import { useTerminalStore, useWindowShown } from "@/stores/terminalStore";
import LeftTerminalTip from "./LeftTerminalTip";
import { useLeftTerminal } from "./useLeftTerminal";

const TABS = [
  { to: "/dashboard", label: "Home", icon: HomeIcon },
  { to: "/devices", label: "Devices", icon: CpuChipIcon },
  { to: "/sessions", label: "Sessions", icon: CommandLineIcon },
];

const TAB =
  "flex flex-1 flex-col items-center gap-0.5 rounded-xl py-1.5 text-sm font-medium text-text-secondary aria-[current]:bg-surface aria-[current]:text-text-primary";

/**
 * The bottom bar of the friendly interface on a narrow window: the three pages used most, and
 * onMore, which opens the drawer with the rest.
 */
export default function FriendlyTabs({ onMore }: { onMore: () => void }) {
  const { pathname } = useLocation();
  const covered = useWindowShown();
  const left = useLeftTerminal();
  const minimizeAll = useTerminalStore((s) => s.minimizeAll);

  return (
    <nav
      aria-label="Shortcuts"
      className="flex gap-1 px-2 pb-[max(0.5rem,env(safe-area-inset-bottom))] pt-1.5"
    >
      {TABS.map(({ to, label, icon: Icon }) => (
        <Link
          key={to}
          to={to}
          onClick={minimizeAll}
          aria-current={
            !covered && pathname.startsWith(to) ? "page" : undefined
          }
          className={TAB}
        >
          <Icon className="h-5 w-5" />
          {label}
        </Link>
      ))}
      <div className="relative flex flex-1">
        <button type="button" onClick={onMore} className={TAB}>
          <Bars3Icon className="h-5 w-5" />
          More
        </button>
        {left && <LeftTerminalTip name={left.deviceName} side="above" />}
      </div>
    </nav>
  );
}

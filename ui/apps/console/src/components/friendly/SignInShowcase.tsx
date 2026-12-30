import { cn } from "@shellhub/design-system/cn";
import DistroIcon from "@/components/common/DistroIcon";

const DEVICES = [
  { name: "greenhouse-pi", system: "Raspberry Pi OS", distro: "raspbian" },
  { name: "web-01", system: "Ubuntu 24.04", distro: "ubuntu" },
];

/**
 * What waits behind the sign-in, drawn with the console's own pieces and told once: Connect is
 * pressed on a device, its terminal opens, a command runs and the session shows up as a sentence.
 * It then stays still, and starts there for someone who asked for less motion. An illustration with
 * made-up names, hidden from screen readers.
 */
export default function SignInShowcase() {
  return (
    <div
      aria-hidden="true"
      className="friendly-showcase flex select-none flex-col justify-center gap-3 p-8"
    >
      {DEVICES.map(({ name, system, distro }, index) => (
        <div
          key={name}
          className="friendly-sheet flex items-center gap-3 bg-surface p-4"
        >
          <DistroIcon
            id={distro}
            className="text-2xl leading-none text-text-secondary"
          />
          <div className="min-w-0 flex-1">
            <p className="truncate font-semibold text-text-primary">{name}</p>
            <p className="flex items-center text-sm text-text-secondary">
              <span className="friendly-dot !ml-0" data-state="on" />
              <span className="truncate">{system}</span>
            </p>
          </div>
          <span
            className={cn("friendly-button", index === 0 && "friendly-press")}
          >
            Connect
          </span>
        </div>
      ))}

      <div
        data-code
        className="friendly-showcase-terminal friendly-enter friendly-sheet p-4 font-mono text-sm"
      >
        <p>
          <b>ana@greenhouse-pi</b>:~${" "}
          <span className="friendly-typed">uptime</span>
        </p>
        <p className="friendly-answer">09:41 up 128 days, load average: 0.04</p>
        <p className="friendly-answer">
          <b>ana@greenhouse-pi</b>:~$ <i className="friendly-caret" />
        </p>
      </div>

      <div className="friendly-enter friendly-enter-last friendly-sheet flex items-center gap-2 bg-surface p-4">
        <span className="friendly-dot" data-state="on" />
        <p className="text-text-primary">
          <b className="font-semibold">ana</b> opened a terminal on{" "}
          <b className="font-semibold">greenhouse-pi</b>
        </p>
      </div>
    </div>
  );
}

import { useLocale } from "@/components/useLocale";
import { m } from "@/paraglide/messages";

/**
 * DeviceSlider is a range input labelled "Devices" in the page's language, with the two ends labelled under it. value runs
 * from min to max and is either a device count or a step into a list of fleet sizes; valueText is
 * what assistive technology reads for it, and minLabel and maxLabel name the two ends.
 */
export function DeviceSlider({
  min,
  max,
  value,
  onChange,
  valueText,
  minLabel,
  maxLabel,
}: {
  min: number;
  max: number;
  value: number;
  onChange: (value: number) => void;
  valueText: string;
  minLabel: string;
  maxLabel: string;
}) {
  const locale = useLocale();
  return (
    <>
      <input
        type="range"
        min={min}
        max={max}
        value={value}
        onChange={(e) => onChange(Number(e.target.value))}
        aria-label={m.demo_form_devices_slider({}, { locale })}
        aria-valuetext={valueText}
        className="h-1.5 w-full cursor-pointer accent-primary"
      />
      <div className="mt-1.5 flex justify-between font-mono text-[10.5px] text-text-muted">
        <span>{minLabel}</span>
        <span>{maxLabel}</span>
      </div>
    </>
  );
}

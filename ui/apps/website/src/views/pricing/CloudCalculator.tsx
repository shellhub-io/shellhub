import { useState } from "react";
import { DeviceSlider } from "@/components/DeviceSlider";
import { Segmented } from "@/components";

type Currency = "USD" | "BRL" | "INR";

const FREE_DEVICES = 3;
const MAX_DEVICES = 200;
const TIERS: { upTo: number; rate: Record<Currency, number> }[] = [
  { upTo: 5, rate: { USD: 3.0, BRL: 6.0, INR: 90.0 } },
  { upTo: 20, rate: { USD: 2.91, BRL: 5.82, INR: 87.3 } },
  { upTo: 35, rate: { USD: 2.82, BRL: 5.65, INR: 84.68 } },
  { upTo: 50, rate: { USD: 2.74, BRL: 5.48, INR: 82.14 } },
  { upTo: 65, rate: { USD: 2.66, BRL: 5.31, INR: 79.68 } },
  { upTo: 80, rate: { USD: 2.58, BRL: 5.15, INR: 77.29 } },
  { upTo: 95, rate: { USD: 2.5, BRL: 5.0, INR: 74.97 } },
  { upTo: 110, rate: { USD: 2.42, BRL: 4.85, INR: 72.72 } },
  { upTo: 125, rate: { USD: 2.35, BRL: 4.7, INR: 70.54 } },
  { upTo: 140, rate: { USD: 2.28, BRL: 4.56, INR: 68.42 } },
  { upTo: 155, rate: { USD: 2.21, BRL: 4.42, INR: 66.37 } },
  { upTo: 170, rate: { USD: 2.15, BRL: 4.29, INR: 64.38 } },
  { upTo: 185, rate: { USD: 2.08, BRL: 4.16, INR: 62.45 } },
  { upTo: 200, rate: { USD: 2.02, BRL: 4.04, INR: 60.57 } },
];

const SYMBOL: Record<Currency, string> = { USD: "$", BRL: "R$", INR: "₹" };

const CURRENCIES = (Object.keys(SYMBOL) as Currency[]).map((c) => ({
  value: c,
  label: c,
}));

function monthlyPrice(devices: number, currency: Currency): number {
  let total = 0;
  let from = FREE_DEVICES;
  for (const [i, tier] of TIERS.entries()) {
    const to = i === TIERS.length - 1 ? Infinity : tier.upTo;
    if (devices > from)
      total += (Math.min(devices, to) - from) * tier.rate[currency];
    from = to;
  }
  return total;
}

function money(value: number, currency: Currency): string {
  return `${SYMBOL[currency]}${value.toLocaleString("en-US", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })}`;
}

/**
 * The Cloud card's calculator: a slider for the number of devices, a currency switch, and the
 * monthly total for that fleet.
 */
export function CloudCalculator() {
  const [devices, setDevices] = useState(10);
  const [currency, setCurrency] = useState<Currency>("USD");
  const total = monthlyPrice(devices, currency);
  const free = devices <= FREE_DEVICES;

  return (
    <div>
      <div className="flex flex-wrap items-end justify-between gap-x-6 gap-y-3">
        <div>
          <p className="text-[2.75rem] font-bold leading-none tabular-nums tracking-[-0.03em]">
            {free ? "Free" : money(total, currency)}
          </p>
          <p className="mt-2 text-sm text-text-secondary">
            {free
              ? `for ${devices === 1 ? "one device" : `${devices} devices`}. The first three are free for as long as you like.`
              : `per month for ${devices} devices, the first three free.`}
          </p>
        </div>
        <Segmented
          label="Currency"
          options={CURRENCIES}
          value={currency}
          onChange={setCurrency}
        />
      </div>

      <div className="mt-6">
        <DeviceSlider
          min={1}
          max={MAX_DEVICES}
          value={devices}
          onChange={setDevices}
          valueText={devices === 1 ? "1 device" : `${devices} devices`}
          minLabel="1 device"
          maxLabel={`${MAX_DEVICES}+ devices`}
        />
      </div>
    </div>
  );
}

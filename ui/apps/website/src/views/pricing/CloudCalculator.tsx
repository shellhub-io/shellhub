import { useState } from "react";
import { Segmented } from "@/components";
import { DeviceSlider } from "@/components/DeviceSlider";
import { useLocale } from "@/components/useLocale";
import { m } from "@/paraglide/messages";
import {
  CURRENCIES,
  currencyOf,
  FREE_DEVICES,
  money,
  monthlyPrice,
  type Currency,
} from "./cloudPrice";

const MAX_DEVICES = 200;

const CURRENCY_OPTIONS = CURRENCIES.map((c) => ({ value: c, label: c }));

/**
 * The Cloud card's calculator: a slider for the number of devices, a currency switch, and the
 * monthly total for that fleet, in the page language's number format. A Portuguese page starts
 * in reais, an English one in dollars.
 */
export function CloudCalculator() {
  const locale = useLocale();
  const [devices, setDevices] = useState(10);
  const [currency, setCurrency] = useState<Currency>(currencyOf(locale));
  const total = monthlyPrice(devices, currency);
  const free = devices <= FREE_DEVICES;

  return (
    <div>
      <div className="flex flex-wrap items-end justify-between gap-x-6 gap-y-3">
        <div>
          <p className="text-[2.75rem] font-bold leading-none tabular-nums tracking-[-0.03em]">
            {free
              ? m.pricing_calc_free({}, { locale })
              : money(total, currency, locale)}
          </p>
          <p className="mt-2 text-sm text-text-secondary">
            {free
              ? devices === 1
                ? m.pricing_calc_free_one({}, { locale })
                : m.pricing_calc_free_many({ count: devices }, { locale })
              : m.pricing_calc_paid({ count: devices }, { locale })}
          </p>
        </div>
        <Segmented
          label={m.pricing_calc_currency({}, { locale })}
          options={CURRENCY_OPTIONS}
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
          valueText={
            devices === 1
              ? m.pricing_calc_one_device({}, { locale })
              : m.pricing_calc_devices({ count: devices }, { locale })
          }
          minLabel={m.pricing_calc_one_device({}, { locale })}
          maxLabel={m.pricing_calc_max({ count: MAX_DEVICES }, { locale })}
        />
      </div>
    </div>
  );
}

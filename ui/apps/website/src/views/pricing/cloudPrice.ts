import { localeFacts, type Locale } from "@/lib/locale";

/** The currencies the site quotes ShellHub Cloud in, in the order a switch lists them. */
export const CURRENCIES = ["USD", "BRL", "INR"] as const;

/** A code from `CURRENCIES`. Every tier has a rate for it, so `monthlyPrice` and `money` take any one. */
export type Currency = (typeof CURRENCIES)[number];

/** How many accepted devices a namespace has before ShellHub Cloud charges for one. */
export const FREE_DEVICES = 3;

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
  { upTo: Infinity, rate: { USD: 2.02, BRL: 4.04, INR: 60.57 } },
];

const SYMBOL: Record<Currency, string> = {
  USD: "$",
  BRL: "R$",
  INR: "₹",
};

/**
 * The monthly total for a fleet of `devices`, before taxes: the free devices cost nothing and each
 * later one costs the rate of the tier it falls in. Every device above 185 costs the last rate.
 */
export function monthlyPrice(devices: number, currency: Currency): number {
  let total = 0;
  let from = FREE_DEVICES;
  for (const { upTo, rate } of TIERS) {
    if (devices > from)
      total += (Math.min(devices, upTo) - from) * rate[currency];
    from = upTo;
  }
  return total;
}

/** Writes an amount with its currency symbol, in the number format of `locale`. */
export function money(
  value: number,
  currency: Currency,
  locale: Locale,
): string {
  return `${SYMBOL[currency]}${value.toLocaleString(localeFacts[locale].lang, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })}`;
}

/** The currency a page in `locale` quotes first: reais in Portuguese, dollars otherwise. */
export const currencyOf = (locale: Locale): Currency =>
  locale === "pt-BR" ? "BRL" : "USD";

/**
 * The rate of the first paid device and of the largest fleets, written in the currency of a page in
 * `locale`, with the number of devices above which that last rate applies.
 */
export function rateSummary(locale: Locale): {
  first: string;
  last: string;
  above: number;
} {
  const currency = currencyOf(locale);
  return {
    first: money(TIERS[0].rate[currency], currency, locale),
    last: money(TIERS[TIERS.length - 1].rate[currency], currency, locale),
    above: TIERS[TIERS.length - 2].upTo,
  };
}

/**
 * A palette colour written as #rrggbb, with its opacity appended as two more hex digits. opacity
 * runs from 0 to 1 and is clamped to that range.
 */
export const withAlpha = (hex: string, opacity: number): string =>
  `${hex}${Math.round(Math.min(1, Math.max(0, opacity)) * 255)
    .toString(16)
    .padStart(2, "0")}`;

/**
 * A palette colour written as #rrggbb, as the "r,g,b" triple a canvas rgba() string takes.
 */
export const rgbTriple = (hex: string): string =>
  [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)).join(",");

/**
 * The colour a fraction t of the way from palette colour a to palette colour b, both written as
 * #rrggbb, as an rgb() string. t runs from 0, which gives a, to 1, which gives b, and is clamped to
 * that range.
 */
export const mix = (a: string, b: string, t: number): string => {
  const k = Math.min(1, Math.max(0, t));
  const from = rgbTriple(a).split(",").map(Number);
  const to = rgbTriple(b).split(",").map(Number);
  return `rgb(${from.map((v, i) => Math.round(v + (to[i] - v) * k)).join(",")})`;
};

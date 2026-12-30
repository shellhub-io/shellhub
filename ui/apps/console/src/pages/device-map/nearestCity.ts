import cities10m from "./cities-10m.json";
import type { Bounds } from "./mapModel";

type City = [longitude: number, latitude: number, name: string, zoom: number];

const WIDEST_PLACE_DEGREES = 3;
const SAME_PLACE_DEGREES = 0.6;
const NEARBY_DEGREES = 4;

/**
 * The city to name bounds by: the most important one right at its centre, or else the nearest within
 * a few degrees. Undefined when bounds span more than one place or no city is near.
 */
export function nearestCity([west, south, east, north]: Bounds):
  | string
  | undefined {
  if (Math.max(east - west, north - south) > WIDEST_PLACE_DEGREES)
    return undefined;

  const longitude = (west + east) / 2;
  const latitude = (south + north) / 2;
  const narrowing = Math.cos((latitude * Math.PI) / 180);
  const byImportance = (cities10m as City[]).map(([lng, lat, name]) => ({
    name,
    away: Math.hypot((lng - longitude) * narrowing, lat - latitude),
  }));
  const here = byImportance.find(({ away }) => away <= SAME_PLACE_DEGREES);
  if (here) return here.name;

  const nearest = byImportance.reduce((best, city) =>
    city.away < best.away ? city : best,
  );
  return nearest.away <= NEARBY_DEGREES ? nearest.name : undefined;
}

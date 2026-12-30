import { useNavigate, useSearchParams } from "react-router-dom";
import type { DeviceLocation } from "@/client";
import {
  areaWithin,
  formatBounds,
  parseBounds,
  type MapArea,
} from "./mapModel";

/**
 * The area picked on the full map, kept in the URL as ?area=west,south,east,north so a link or a
 * reload opens on it. It is null until read says the locations were read once, and while the value
 * is missing or does not parse. pick replaces the URL, and with null drops the area from it.
 */
export function useMapArea(locations: DeviceLocation[], read: boolean) {
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();
  const picked = parseBounds(searchParams.get("area"));
  const area = picked && read ? areaWithin(locations, picked) : null;

  const pick = (selected: MapArea | null) => {
    if (!selected && !searchParams.has("area")) return;
    void navigate(
      { search: selected ? `?area=${formatBounds(selected.bounds)}` : "" },
      { replace: true },
    );
  };

  return { area, pick };
}

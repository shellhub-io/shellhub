import type { ExpressionSpecification, Map as MapLibre } from "maplibre-gl";
import type { Bounds, MapMode, MapPalette } from "./mapModel";

const STEPS = 24;
const PIXEL_RATIO = 3;
const THICKNESS = 4;
const HALO_THICKNESS = 1.4;
const HALO_RIPPLES = [
  [0.78, 0.38],
  [0.89, 0.22],
  [1, 0.1],
] as const;
const RIPPLE_COUNTS = [1, 2, 3] as const;

/**
 * The ripples drawn around a cluster, thin rings fading outwards from its share ring: one for a
 * cluster of up to nine places, two for tens of them, three for hundreds or more.
 */
export const CLUSTER_RIPPLES: ExpressionSpecification = [
  "step",
  ["get", "point_count"],
  "ripples-1",
  10,
  "ripples-2",
  100,
  "ripples-3",
];

/**
 * How many pixels past a mark's radius its outermost ripple is drawn.
 */
export const HALO_GAP = 13;

/**
 * The radius, in pixels, the ring images are drawn at; a mark of another radius scales them.
 */
export const RING_RADIUS = 24;

function blankImage() {
  const size = RING_RADIUS * 2 * PIXEL_RATIO;
  const canvas = document.createElement("canvas");
  canvas.width = size;
  canvas.height = size;
  const context = canvas.getContext("2d")!;
  const arc = (
    color: string,
    from: number,
    to: number,
    radius: number,
    thickness: number,
    alpha = 1,
  ) => {
    context.beginPath();
    context.arc(
      size / 2,
      size / 2,
      (radius - thickness / 2) * PIXEL_RATIO,
      from * 2 * Math.PI - Math.PI / 2,
      to * 2 * Math.PI - Math.PI / 2,
    );
    context.lineWidth = thickness * PIXEL_RATIO;
    context.strokeStyle = color;
    context.globalAlpha = alpha;
    context.stroke();
    context.globalAlpha = 1;
  };

  return { arc, done: () => context.getImageData(0, 0, size, size) };
}

function drawRing(online: string, rest: string, share: number): ImageData {
  const { arc, done } = blankImage();
  if (share < 1) arc(rest, 0, 1, RING_RADIUS, THICKNESS);
  if (share > 0) arc(online, 0, share, RING_RADIUS, THICKNESS);

  return done();
}

function drawRipples(color: string, count: number): ImageData {
  const { arc, done } = blankImage();
  for (const [reach, alpha] of HALO_RIPPLES.slice(0, count)) {
    arc(color, 0, 1, RING_RADIUS * reach, HALO_THICKNESS, alpha);
  }

  return done();
}

/**
 * Gives map the images ringImage and CLUSTER_RIPPLES name: a ring for each step of the share
 * online, and the ripples. It throws where the browser has no 2D canvas.
 */
export function addRingImages(map: MapLibre, palette: MapPalette) {
  for (let step = 0; step <= STEPS; step++) {
    map.addImage(
      `ring-${step}`,
      drawRing(palette.online, palette.muted, step / STEPS),
      { pixelRatio: PIXEL_RATIO },
    );
  }
  for (const count of RIPPLE_COUNTS) {
    map.addImage(`ripples-${count}`, drawRipples(palette.label, count), {
      pixelRatio: PIXEL_RATIO,
    });
  }
}

function edge(side: string, coordinate: string): ExpressionSpecification {
  return ["coalesce", ["get", side], ["get", coordinate]];
}

/**
 * Whether a mark lies wholly inside the bounds picked. A cluster must carry the west, south, east
 * and north of its points; a point is read by its own position.
 */
export function isPicked(picked?: Bounds): ExpressionSpecification {
  if (!picked) return ["==", 0, 1];

  const [west, south, east, north] = picked;
  return [
    "all",
    [">=", edge("west", "longitude"), west],
    [">=", edge("south", "latitude"), south],
    ["<=", edge("east", "longitude"), east],
    ["<=", edge("north", "latitude"), north],
  ];
}

/**
 * The ring image of a mark for its share online. A share short of none or all never rounds to it,
 * so one device of a hundred still shows. Under online the ring is all green, and under offline all
 * grey, since every device counted is one or the other.
 */
export function ringImage(mode: MapMode): ExpressionSpecification {
  const share: ExpressionSpecification = [
    "/",
    ["get", "online"],
    ["max", ["get", "devices"], 1],
  ];
  const step: ExpressionSpecification = [
    "case",
    ["<=", share, 0],
    0,
    [">=", share, 1],
    STEPS,
    ["max", 1, ["min", STEPS - 1, ["round", ["*", share, STEPS]]]],
  ];
  const shown = { all: step, online: STEPS, offline: 0 }[mode];

  return ["concat", "ring-", ["to-string", shown]];
}

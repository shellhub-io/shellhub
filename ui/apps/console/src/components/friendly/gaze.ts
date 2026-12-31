const NEAR_PX = 180;
const FULL_TURN_PX = 90;
const REACH_X = 1.5;
const REACH_Y = 2;

/**
 * Where the pupils sit, from the middle of their eyes and in the face's own units, for a pointer dx
 * and dy pixels away from the face. They turn further the further it goes, up to the edge of the
 * eye. Null when the pointer is too far for the face to notice.
 */
export function gazeAt(
  dx: number,
  dy: number,
): { x: number; y: number } | null {
  const distance = Math.hypot(dx, dy);
  if (distance > NEAR_PX) return null;
  const turn = Math.min(1, distance / FULL_TURN_PX);
  const angle = Math.atan2(dy, dx);
  return {
    x: Math.cos(angle) * turn * REACH_X,
    y: Math.sin(angle) * turn * REACH_Y,
  };
}

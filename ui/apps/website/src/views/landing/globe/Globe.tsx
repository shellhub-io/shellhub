import { geoOrthographic, geoPath } from "d3-geo";
import { useEffect, useRef, type RefObject } from "react";
import { feature } from "topojson-client";
import type { GeometryCollection, Topology } from "topojson-specification";
import land110m from "world-atlas/land-110m.json";
import { prefersReducedMotion } from "@/lib/motion";
import { C } from "@/lib/palette";
import { CLOUD_MARK } from "./cloudMark";
import {
  DEVICES,
  type FleetDevice,
  PRINCIPALS,
  type LonLat,
  type PrincipalKind,
  type SessionKind,
} from "./fleet";

type Vec3 = readonly [number, number, number];
type Point = readonly [number, number];

interface Login {
  from: Vec3;
  to: Vec3;
  event: GlobeLogin;
  start: number;
  lit: boolean;
}

/**
 * A login the globe has played to its end: who opened it and whether a person, an AI agent or an
 * automation, the session it opened, as which user, on which device, and whether it was refused.
 */
export interface GlobeLogin {
  who: string;
  kind: PrincipalKind;
  noun?: string;
  session: SessionKind;
  login: string;
  hostname: string;
  refused: boolean;
}

const SPIN = 0.0009;
const EMPTY_STRETCHES: readonly (readonly [
  middle: number,
  halfWidth: number,
])[] = [
  [(-165 * Math.PI) / 180, (55 * Math.PI) / 180],
  [(108 * Math.PI) / 180, (24 * Math.PI) / 180],
];
const OVER_WATER_SPEEDUP = 2.2;
const TILT = -0.2;
const ONLINE_MIN_MS = 9000;
const ONLINE_SPREAD_MS = 9000;
const SPAWN_MS = 3200;
const START_LONGITUDE = (-85 * Math.PI) / 180;
const HORIZON = 0.37;
const DEVICE_SPACING = 0.03;
const DEVICE_PX = 6.5;
const BALL_PX = 4.5;
const TRAIL_PX = 2.2;
const HUB_FALLBACK_Y = 0.12;
const MARK_PX = 44;
const UP_MS = 1400;
const AT_HUB_MS = 300;
const DOWN_MS = 1400;
const LAND_MS = 900;
const STOP_MS = 420;
const HOLD_MS = 520;
const FADE_MS = 700;
function toVec(at: LonLat): Vec3 {
  const lon = (at[0] * Math.PI) / 180;
  const lat = (at[1] * Math.PI) / 180;
  return [
    Math.cos(lat) * Math.sin(lon),
    Math.sin(lat),
    Math.cos(lat) * Math.cos(lon),
  ];
}

const LAND = feature(
  land110m as unknown as Topology<{ land: GeometryCollection }>,
  "land",
);

function apart(devices: readonly FleetDevice[]): FleetDevice[] {
  return devices.reduce<FleetDevice[]>((kept, device) => {
    const at = toVec(device.at);
    const crowded = kept.some((other) => {
      const [x, y, z] = toVec(other.at);
      return Math.acos(at[0] * x + at[1] * y + at[2] * z) < DEVICE_SPACING;
    });
    return crowded ? kept : [...kept, device];
  }, []);
}

const ease = (u: number) => u * u * (3 - 2 * u);

function bezier(p0: Point, p1: Point, p2: Point, u: number): Point {
  const v = 1 - u;
  return [
    v * v * p0[0] + 2 * v * u * p1[0] + u * u * p2[0],
    v * v * p0[1] + 2 * v * u * p1[1] + u * u * p2[1],
  ];
}

/**
 * The landing hero's globe, drawn as the section's background: pale rounded continents on a flat sea,
 * wider than the viewport, its northern cap rising as a horizon under horizonBelow, with an example
 * fleet marked on it and one ShellHub mark centred on hubAt, or near the top of the section without
 * it. Every login climbs from a device in view to the mark and comes down on its target, which a
 * ring marks; a refused one ends at the mark, which turns red. Devices go offline and come back on
 * their own clocks. It turns faster while the Pacific or Siberia faces the viewer, where there is
 * nothing to see. Drag turns it. With reduced motion it is drawn once, still, with every device
 * online and no logins played. onLogin hears each login as it reaches the mark. The places and
 * people are illustration.
 */
export function Globe({
  className,
  horizonBelow,
  hubAt,
  onLogin,
}: {
  className?: string;
  horizonBelow?: RefObject<HTMLElement | null>;
  hubAt?: RefObject<HTMLElement | null>;
  onLogin?: (login: GlobeLogin) => void;
}) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const report = useRef(onLogin);
  useEffect(() => {
    report.current = onLogin;
  });

  useEffect(() => {
    const canvas = canvasRef.current;
    const ctx = canvas?.getContext("2d");
    if (!canvas || !ctx) return;
    const anchor = horizonBelow?.current ?? null;
    const hubAnchor = hubAt?.current ?? null;
    const reduce = prefersReducedMotion();
    const mark = CLOUD_MARK.map((d) => new Path2D(d));
    const devices = apart(DEVICES).map((d, i) => ({
      v: toVec(d.at),
      hostname: d.hostname,
      period: ONLINE_MIN_MS + ((i * 2654435761) % ONLINE_SPREAD_MS),
      phase: i * 2.399,
    }));
    const online = (d: (typeof devices)[number], now: number) =>
      reduce
        ? 1
        : Math.max(
            0,
            Math.min(1, (Math.sin(now / d.period + d.phase) + 0.45) / 0.3),
          );

    let W = 0;
    let H = 0;
    let dpr = 1;
    let R = 0;
    let cx = 0;
    let cy = 0;
    let hub: Point = [0, 0];
    let rot = START_LONGITUDE;
    let drag: { x: number; r: number } | null = null;
    let next = 0;
    const logins: Login[] = [];
    let hubLit = -Infinity;

    const resize = () => {
      const r = canvas.getBoundingClientRect();
      dpr = Math.min(2, window.devicePixelRatio || 1);
      W = canvas.width = Math.round(r.width * dpr);
      H = canvas.height = Math.round(r.height * dpr);
      R = Math.max(Math.min(W * 0.55, 1100 * dpr), H * 0.9);
      cx = W * 0.5;
      const horizon = anchor
        ? (anchor.getBoundingClientRect().bottom - r.top) * dpr
        : H * HORIZON;
      cy = horizon + R;
      const h = hubAnchor?.getBoundingClientRect();
      hub = h
        ? [
            (h.left + h.width / 2 - r.left) * dpr,
            (h.top + h.height / 2 - r.top) * dpr,
          ]
        : [cx, H * HUB_FALLBACK_Y];
    };

    const project = ([x, y, z]: Vec3): [number, number, number] => {
      const c = Math.cos(rot);
      const s = Math.sin(rot);
      const X = x * c - z * s;
      const Z = x * s + z * c;
      const ct = Math.cos(TILT);
      const st = Math.sin(TILT);
      return [cx + X * R, cy - (y * ct - Z * st) * R, y * st + Z * ct];
    };
    const flat = ([x, y]: readonly number[]): Point => [x, y];

    const spawn = () => {
      const now = performance.now();
      const visible = devices.filter((d) => {
        const p = project(d.v);
        return p[2] > 0.3 && p[1] < H * 0.97 && online(d, now) === 1;
      });
      if (visible.length < 2) return;
      const a = visible[Math.floor(Math.random() * visible.length)];
      const b = visible[Math.floor(Math.random() * visible.length)];
      if (a === b) return;
      const turn = next++;
      const who = PRINCIPALS[turn % PRINCIPALS.length];
      const round = Math.floor(turn / PRINCIPALS.length);
      logins.push({
        from: a.v,
        to: b.v,
        event: {
          who: who.name,
          kind: who.kind,
          noun: who.noun,
          session: who.sessions[round % who.sessions.length],
          login: who.login,
          hostname: b.hostname,
          refused: Boolean(who.refused),
        },
        start: performance.now(),
        lit: false,
      });
    };

    const bow = (device: Point): Point => [
      device[0] + (device[0] - hub[0]) * 0.35,
      hub[1] + (device[1] - hub[1]) * 0.25,
    ];

    const strokeCurve = (
      p0: Point,
      c: Point,
      p2: Point,
      u0: number,
      u1: number,
    ) => {
      if (u1 - u0 < 0.001) return;
      const n = 28;
      const left: Point[] = [];
      const right: Point[] = [];
      for (let j = 0; j <= n; j++) {
        const u = u0 + ((u1 - u0) * j) / n;
        const at = bezier(p0, c, p2, u);
        const ahead = bezier(p0, c, p2, u + 0.01);
        const turn = Math.atan2(ahead[1] - at[1], ahead[0] - at[0]);
        const half = ((TRAIL_PX / 2) * dpr * j) / n;
        left.push([
          at[0] - Math.sin(turn) * half,
          at[1] + Math.cos(turn) * half,
        ]);
        right.unshift([
          at[0] + Math.sin(turn) * half,
          at[1] - Math.cos(turn) * half,
        ]);
      }
      ctx.fillStyle = C.primaryLight;
      ctx.beginPath();
      for (const [x, y] of [...left, ...right]) ctx.lineTo(x, y);
      ctx.fill();
    };

    const ball = ([x, y]: Point, color: string = C.primary) => {
      ctx.fillStyle = C.bg;
      ctx.beginPath();
      ctx.arc(x, y, (BALL_PX + 1.5) * dpr, 0, 7);
      ctx.fill();
      ctx.fillStyle = color;
      ctx.beginPath();
      ctx.arc(x, y, BALL_PX * dpr, 0, 7);
      ctx.fill();
    };

    const earth = geoOrthographic().clipAngle(90);
    const drawLand = geoPath(earth, ctx);
    const drawEarth = () => {
      earth
        .scale(R)
        .translate([cx, cy])
        .rotate([(-rot * 180) / Math.PI, (-TILT * 180) / Math.PI]);
      ctx.fillStyle = C.sea;
      ctx.beginPath();
      ctx.arc(cx, cy, R, 0, 7);
      ctx.fill();
      ctx.fillStyle = C.land;
      ctx.beginPath();
      drawLand(LAND);
      ctx.fill();
    };

    const lying = (
      [x, y, z]: readonly [number, number, number],
      color: string,
      radius: number,
      alpha = 1,
    ) => {
      ctx.globalAlpha = alpha;
      ctx.fillStyle = color;
      ctx.beginPath();
      ctx.ellipse(
        x,
        y,
        radius * dpr * Math.max(0.2, z),
        radius * dpr,
        Math.atan2(y - cy, x - cx),
        0,
        7,
      );
      ctx.fill();
      ctx.globalAlpha = 1;
    };

    const draw = (now: number) => {
      ctx.clearRect(0, 0, W, H);
      drawEarth();

      for (const d of devices) {
        const at = project(d.v);
        if (at[2] <= 0.05) continue;
        const near = Math.min(1, at[2] / 0.3);
        const on = online(d, now);
        const size = DEVICE_PX * (0.7 + 0.3 * at[2]);
        lying(at, C.bg, size, near);
        lying(at, C.borderLight, size * 0.5, near);
        lying(at, C.awake, size * 0.5, near * on);
      }

      for (let i = logins.length - 1; i >= 0; i--) {
        const l = logins[i];
        const t = now - l.start;
        const P = flat(project(l.from));
        const Q = flat(project(l.to));
        const cUp = bow(P);

        if (t < UP_MS) {
          const u = ease(t / UP_MS);
          strokeCurve(P, cUp, hub, Math.max(0, u - 0.4), u);
          ball(bezier(P, cUp, hub, u));
          continue;
        }
        const tA = t - UP_MS;
        if (!l.lit) {
          l.lit = true;
          hubLit = now;
          report.current?.(l.event);
        }
        strokeCurve(P, cUp, hub, 0.6 + 0.4 * Math.min(1, tA / AT_HUB_MS), 1);
        if (l.event.refused) {
          if (tA >= STOP_MS + HOLD_MS + FADE_MS) logins.splice(i, 1);
          continue;
        }
        if (tA < AT_HUB_MS) continue;
        const cDown = bow(Q);
        const tD = tA - AT_HUB_MS;
        if (tD < DOWN_MS) {
          const u = ease(tD / DOWN_MS);
          strokeCurve(hub, cDown, Q, Math.max(0, u - 0.4), u);
          ball(bezier(hub, cDown, Q, u));
          continue;
        }
        const k = (tD - DOWN_MS) / LAND_MS;
        if (k > 1) {
          logins.splice(i, 1);
          continue;
        }
        strokeCurve(hub, cDown, Q, Math.min(1, 0.6 + k), 1);
        const [, , depth] = project(l.to);
        ctx.globalAlpha = Math.max(0, 0.7 * (1 - k));
        ctx.strokeStyle = C.primaryLight;
        ctx.lineWidth = 1.5 * dpr;
        ctx.beginPath();
        ctx.ellipse(
          Q[0],
          Q[1],
          (DEVICE_PX + 10 * k) * dpr * Math.max(0.2, depth),
          (DEVICE_PX + 10 * k) * dpr,
          Math.atan2(Q[1] - cy, Q[0] - cx),
          0,
          7,
        );
        ctx.stroke();
        ctx.globalAlpha = 1;
      }

      const refused = logins.some(
        (l) => l.event.refused && now - l.start >= UP_MS,
      );
      const bump = reduce ? 0 : Math.max(0, 1 - (now - hubLit) / 350);
      const pop = 1 + Math.sin(bump * Math.PI) * 0.06;
      const scale = (MARK_PX * dpr * 0.82) / 48;
      const [mx, my0] = hub;
      const my = reduce ? my0 : my0 + Math.sin(now / 1100) * 2.5 * dpr;
      ctx.save();
      ctx.translate(mx, my);
      ctx.scale(pop, pop);
      ctx.fillStyle = C.bg;
      ctx.beginPath();
      ctx.arc(0, 0, MARK_PX * 0.7 * dpr, 0, 7);
      ctx.fill();
      ctx.scale(scale, scale);
      ctx.translate(-29, -21);
      ctx.fillStyle = refused ? C.red : C.primary;
      for (const p of mark) ctx.fill(p);
      ctx.restore();
    };

    let raf = 0;
    let onScreen = true;
    const overEmptiness = () =>
      Math.max(
        ...EMPTY_STRETCHES.map(([middle, halfWidth]) => {
          const away = Math.atan2(
            Math.sin(rot - middle),
            Math.cos(rot - middle),
          );
          return Math.max(0, 1 - Math.abs(away) / halfWidth);
        }),
      );
    const loop = (now: number) => {
      if (!drag) rot += SPIN * (1 + OVER_WATER_SPEEDUP * ease(overEmptiness()));
      draw(now);
      raf = onScreen ? requestAnimationFrame(loop) : 0;
    };

    resize();
    const ro = new ResizeObserver(() => {
      resize();
      if (reduce) draw(performance.now());
    });
    ro.observe(canvas);
    if (anchor) ro.observe(anchor);
    if (hubAnchor) ro.observe(hubAnchor);
    const io = new IntersectionObserver(([entry]) => {
      onScreen = entry.isIntersecting;
      if (onScreen && !raf && !reduce) raf = requestAnimationFrame(loop);
    });
    io.observe(canvas);

    let spawner = 0;
    if (reduce) {
      draw(performance.now());
    } else {
      raf = requestAnimationFrame(loop);
      spawn();
      spawner = window.setInterval(() => {
        if (onScreen && !document.hidden) spawn();
      }, SPAWN_MS);
    }

    const down = (e: PointerEvent) => {
      drag = { x: e.clientX, r: rot };
      canvas.setPointerCapture(e.pointerId);
    };
    const move = (e: PointerEvent) => {
      if (!drag) return;
      rot = drag.r + (e.clientX - drag.x) * 0.005;
      if (reduce) draw(performance.now());
    };
    const up = () => {
      drag = null;
    };
    canvas.addEventListener("pointerdown", down);
    canvas.addEventListener("pointermove", move);
    canvas.addEventListener("pointerup", up);
    canvas.addEventListener("pointercancel", up);

    return () => {
      cancelAnimationFrame(raf);
      window.clearInterval(spawner);
      ro.disconnect();
      io.disconnect();
      canvas.removeEventListener("pointerdown", down);
      canvas.removeEventListener("pointermove", move);
      canvas.removeEventListener("pointerup", up);
      canvas.removeEventListener("pointercancel", up);
    };
  }, [horizonBelow, hubAt]);

  return (
    <div className={className}>
      <canvas
        ref={canvasRef}
        className="absolute inset-0 w-full h-full cursor-grab active:cursor-grabbing touch-pan-y"
        aria-hidden="true"
      />
    </div>
  );
}

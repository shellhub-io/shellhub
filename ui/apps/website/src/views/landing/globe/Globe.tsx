import { useEffect, useRef, type RefObject } from "react";
import { C } from "@shellhub/design-system/constants";
import { mix, rgbTriple } from "@/lib/color";
import { prefersReducedMotion } from "@/lib/motion";
import { CLOUD_MARK } from "./cloudMark";
import { LAND_MASK, MASK_LAT_MAX, MASK_LAT_MIN } from "./landMask";
import {
  DEVICES,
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

const DOT_SPACING_PX = 9;
const MIN_DOT_STEP = 0.2;
const MAX_DOT_STEP = 2;
const SPIN = 0.0009;
const TILT = 0.32;
const ONLINE_MIN_MS = 9000;
const ONLINE_SPREAD_MS = 9000;
const SPAWN_MS = 3200;
const START_LONGITUDE = (-85 * Math.PI) / 180;
const HORIZON = 0.37;
const HALO_K = 1.2;
const HUB_FALLBACK_Y = 0.12;
const MARK_PX = 44;
const UP_MS = 1400;
const AT_HUB_MS = 300;
const DOWN_MS = 1400;
const LAND_MS = 900;
const STOP_MS = 420;
const HOLD_MS = 520;
const FADE_MS = 700;
const BLUE = rgbTriple(C.primaryLight);
const RED = rgbTriple(C.red);
const PRIMARY = rgbTriple(C.primary);
const GREEN = rgbTriple(C.green);
const MUTED = rgbTriple(C.textMuted);

function toVec(at: LonLat): Vec3 {
  const lon = (at[0] * Math.PI) / 180;
  const lat = (at[1] * Math.PI) / 180;
  return [
    Math.cos(lat) * Math.sin(lon),
    Math.sin(lat),
    Math.cos(lat) * Math.cos(lon),
  ];
}

function landDots(step: number, fromLat: number): Vec3[] {
  const bytes = Uint8Array.from(atob(LAND_MASK), (c) => c.charCodeAt(0));
  const isLand = (lon: number, lat: number) => {
    const bit = (Math.floor(lat) - MASK_LAT_MIN) * 360 + Math.floor(lon) + 180;
    return (bytes[bit >> 3] >> (bit & 7)) & 1;
  };
  const dots: Vec3[] = [];
  const start = Math.max(MASK_LAT_MIN + 4, fromLat);
  for (let lat = start; lat <= MASK_LAT_MAX - 4; lat += step) {
    const n = Math.max(
      1,
      Math.round((360 * Math.cos((lat * Math.PI) / 180)) / step),
    );
    for (let i = 0; i < n; i++) {
      const lon = -180 + (i * 360) / n;
      if (isLand(lon, lat)) dots.push(toVec([lon, lat]));
    }
  }
  return dots;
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
 * The landing hero's globe, drawn as the section's background: an example fleet on a dotted
 * Earth wider than the viewport, its northern cap rising as a horizon under horizonBelow, and one
 * ShellHub mark centred on hubAt, or near the top of the section without it. Every login climbs
 * from a device in view to the mark and comes down to its target; an allowed one lands with a
 * ring, a refused one ends at the mark, which turns red. Devices go offline and come back on their
 * own clocks. Drag turns it. With reduced motion it is drawn once, still, with every device online
 * and no logins played. onLogin hears each login as it reaches the mark. The places and people
 * are illustration.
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
    let dots: Vec3[] = [];
    let dotStep = 0;
    let dotFromLat = 0;
    const mark = CLOUD_MARK.map((d) => new Path2D(d));
    const devices = DEVICES.map((d, i) => ({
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
      const step = Math.min(
        MAX_DOT_STEP,
        Math.max(MIN_DOT_STEP, (DOT_SPACING_PX * dpr * 180) / (R * Math.PI)),
      );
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
      const lowestOnScreen = (cy - H) / (Math.cos(TILT) * R);
      const fromLat =
        (Math.asin(Math.max(-1, Math.min(1, lowestOnScreen))) * 180) / Math.PI -
        2;
      if (
        Math.abs(step - dotStep) > step * 0.05 ||
        Math.abs(fromLat - dotFromLat) > 1
      ) {
        dotStep = step;
        dotFromLat = fromLat;
        dots = landDots(step, fromLat);
      }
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
      alpha: number,
    ) => {
      const n = 32;
      ctx.lineWidth = 1.1 * dpr;
      ctx.lineCap = "round";
      for (let j = 1; j <= n; j++) {
        const a = bezier(p0, c, p2, u0 + ((u1 - u0) * (j - 1)) / n);
        const b = bezier(p0, c, p2, u0 + ((u1 - u0) * j) / n);
        ctx.strokeStyle = `rgba(${BLUE},${alpha * (0.05 + (0.45 * j) / n)})`;
        ctx.beginPath();
        ctx.moveTo(a[0], a[1]);
        ctx.lineTo(b[0], b[1]);
        ctx.stroke();
      }
    };

    const bead = ([x, y]: Point, alpha: number) => {
      const size = 2 * dpr;
      const g = ctx.createRadialGradient(x, y, 0, x, y, size * 5);
      g.addColorStop(0, `rgba(${BLUE},${0.35 * alpha})`);
      g.addColorStop(1, `rgba(${BLUE},0)`);
      ctx.fillStyle = g;
      ctx.beginPath();
      ctx.arc(x, y, size * 5, 0, 7);
      ctx.fill();
      ctx.fillStyle = `rgba(255,255,255,${0.6 * alpha})`;
      ctx.beginPath();
      ctx.arc(x, y, size, 0, 7);
      ctx.fill();
    };

    const draw = (now: number) => {
      ctx.clearRect(0, 0, W, H);
      const haloR = R * HALO_K;
      const halo = ctx.createRadialGradient(cx, cy, R * 0.92, cx, cy, haloR);
      halo.addColorStop(0, `rgba(${PRIMARY},.22)`);
      halo.addColorStop(1, `rgba(${PRIMARY},0)`);
      ctx.fillStyle = halo;
      ctx.beginPath();
      ctx.arc(cx, cy, haloR, 0, 7);
      ctx.fill();
      const body = ctx.createRadialGradient(
        cx - R * 0.35,
        cy - R * 0.4,
        R * 0.05,
        cx,
        cy,
        R,
      );
      body.addColorStop(0, C.bg);
      body.addColorStop(1, C.bg);
      ctx.fillStyle = body;
      ctx.beginPath();
      ctx.arc(cx, cy, R, 0, 7);
      ctx.fill();
      ctx.strokeStyle = `rgba(${PRIMARY},.45)`;
      ctx.lineWidth = dpr;
      ctx.beginPath();
      ctx.arc(cx, cy, R, 0, 7);
      ctx.stroke();

      const dr = 1.1 * dpr;
      ctx.fillStyle = C.primaryLight;
      for (const d of dots) {
        const [x, y, z] = project(d);
        if (z <= 0.02) continue;
        ctx.globalAlpha = 0.16 + z * 0.74;
        ctx.fillRect(x - dr, y - dr, dr * 2, dr * 2);
      }
      ctx.globalAlpha = 1;

      for (const d of devices) {
        const [x, y, z] = project(d.v);
        if (z <= 0.05) continue;
        const on = online(d, now);
        ctx.fillStyle = `rgba(${MUTED},${(1 - on) * (0.25 + z * 0.35)})`;
        ctx.beginPath();
        ctx.arc(x, y, 1.8 * dpr, 0, 7);
        ctx.fill();
        if (on === 0) continue;
        const pulse = reduce ? 0 : (Math.sin(now / 900 + x * 0.01) + 1) / 2;
        ctx.fillStyle = `rgba(${GREEN},${0.16 * (1 - pulse) * z * on})`;
        ctx.beginPath();
        ctx.arc(x, y, (4 + pulse * 6) * dpr * on, 0, 7);
        ctx.fill();
        ctx.fillStyle = `rgba(${GREEN},${(0.5 + z * 0.5) * on})`;
        ctx.beginPath();
        ctx.arc(x, y, 2.2 * dpr * on, 0, 7);
        ctx.fill();
      }

      for (let i = logins.length - 1; i >= 0; i--) {
        const l = logins[i];
        const t = now - l.start;
        const P = flat(project(l.from));
        const Q = flat(project(l.to));
        const cUp = bow(P);

        if (t < UP_MS) {
          const u = ease(t / UP_MS);
          strokeCurve(P, cUp, hub, Math.max(0, u - 0.5), u, 1);
          bead(bezier(P, cUp, hub, u), 1);
          continue;
        }
        const tA = t - UP_MS;
        if (!l.lit) {
          l.lit = true;
          hubLit = now;
          report.current?.(l.event);
        }
        const linger = Math.min(1, tA / 900);
        strokeCurve(
          P,
          cUp,
          hub,
          Math.min(1, 0.5 + 0.5 * linger),
          1,
          1 - linger,
        );
        if (l.event.refused) {
          if (tA > STOP_MS + HOLD_MS + FADE_MS) {
            logins.splice(i, 1);
            continue;
          }
          if (tA >= STOP_MS) hubLit = now - 100;
          else bead(hub, 1 - tA / STOP_MS);
          continue;
        }
        if (tA < AT_HUB_MS) {
          bead(hub, 1 - tA / AT_HUB_MS);
          continue;
        }
        const cDown = bow(Q);
        const tD = tA - AT_HUB_MS;
        if (tD < DOWN_MS) {
          const u = ease(tD / DOWN_MS);
          strokeCurve(hub, cDown, Q, Math.max(0, u - 0.5), u, 1);
          bead(bezier(hub, cDown, Q, u), 1);
          continue;
        }
        const tL = tD - DOWN_MS;
        if (tL > LAND_MS) {
          logins.splice(i, 1);
          continue;
        }
        const k = tL / LAND_MS;
        strokeCurve(hub, cDown, Q, Math.min(1, 0.5 + 0.5 * k), 1, 1 - k);
        ctx.strokeStyle = `rgba(${BLUE},${0.5 * (1 - k)})`;
        ctx.lineWidth = dpr;
        ctx.beginPath();
        ctx.arc(Q[0], Q[1], (3 + k * 12) * dpr, 0, 7);
        ctx.stroke();
      }

      const refused = logins.some(
        (l) => l.event.refused && now - l.start >= UP_MS + STOP_MS,
      );
      const scale = (MARK_PX * dpr) / 48;
      const [mx, my0] = hub;
      const my = reduce ? my0 : my0 + Math.sin(now / 1100) * 2.5 * dpr;
      const bright = Math.max(0, 1 - (now - hubLit) / 900);
      const col = refused ? RED : BLUE;
      ctx.fillStyle = C.bg;
      ctx.beginPath();
      ctx.arc(mx, my + dpr, MARK_PX * 0.66 * dpr, 0, 7);
      ctx.fill();
      const glowR = (28 + bright * 20) * dpr;
      const glow = ctx.createRadialGradient(mx, my, 0, mx, my, glowR);
      glow.addColorStop(0, `rgba(${col},${0.16 + bright * 0.3})`);
      glow.addColorStop(1, `rgba(${col},0)`);
      ctx.fillStyle = glow;
      ctx.beginPath();
      ctx.arc(mx, my, glowR, 0, 7);
      ctx.fill();
      ctx.save();
      ctx.translate(mx - 29 * scale, my - 21 * scale);
      ctx.scale(scale, scale);
      ctx.fillStyle = refused ? C.red : mix(C.primary, C.primaryLight, bright);
      for (const p of mark) ctx.fill(p);
      ctx.restore();
    };

    let raf = 0;
    let onScreen = true;
    const loop = (now: number) => {
      if (!drag) rot += SPIN;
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
        className="absolute inset-0 w-full h-full opacity-70 cursor-grab active:cursor-grabbing touch-pan-y"
        aria-hidden="true"
      />
      <div className="absolute inset-0 pointer-events-none bg-[radial-gradient(ellipse_60%_50%_at_50%_100%,var(--tw-gradient-stops))] from-transparent from-50% to-background/50" />
    </div>
  );
}

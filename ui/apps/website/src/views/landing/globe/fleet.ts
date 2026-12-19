/**
 * A point on the globe as longitude and latitude, in degrees.
 */
export type LonLat = readonly [number, number];

/**
 * A device in the example fleet: where it sits and the hostname the console would show.
 */
export interface FleetDevice {
  at: LonLat;
  hostname: string;
}

/**
 * Who opens a login: a member, an AI agent, or an automation the customer wrote.
 */
export type PrincipalKind =
  | "person"
  | "claude"
  | "openai"
  | "gemini"
  | "automation";

/**
 * What a login opens on the device.
 */
export type SessionKind = "shell" | "exec" | "sftp" | "port forward";

/**
 * Someone, or something, that opens SSH logins: a member, an AI agent or an automation, by the
 * name a reader would use, what an agent or automation is called (agent, pipeline, playbook), the
 * user it logs in as, and the sessions it opens in turn.
 */
export interface FleetPrincipal {
  name: string;
  kind: PrincipalKind;
  noun?: string;
  login: string;
  sessions: readonly SessionKind[];
  refused?: boolean;
}

/**
 * The devices the hero globe draws. Examples only, spread over the regions a field fleet
 * lives in.
 */
export const DEVICES: readonly FleetDevice[] = [
  { at: [9.99, 53.55], hostname: "edge-gateway-01" },
  { at: [4.48, 51.92], hostname: "edge-gateway-02" },
  { at: [10.75, 59.91], hostname: "sensor-lobby" },
  { at: [-46.63, -23.55], hostname: "gw-agro-12" },
  { at: [-100.31, 25.67], hostname: "kiosk-mx-07" },
  { at: [-114.07, 51.05], hostname: "kiosk-calgary" },
  { at: [28.05, -26.2], hostname: "arm-controller" },
  { at: [103.82, 1.35], hostname: "build-runner" },
  { at: [144.96, -37.81], hostname: "vision-node-01" },
  { at: [77.59, 12.97], hostname: "test-rig-alpha" },
  { at: [-70.66, -33.45], hostname: "gw-mining-03" },
  { at: [36.82, -1.29], hostname: "pump-ctl-04" },
  { at: [126.98, 37.57], hostname: "line-plc-22" },
  { at: [-9.14, 38.72], hostname: "wind-turbine-09" },
  { at: [-87.63, 41.88], hostname: "cold-room-02" },
  { at: [55.27, 25.2], hostname: "meter-hub-15" },
  { at: [-95.37, 29.76], hostname: "rig-gw-31" },
  { at: [21.01, 52.23], hostname: "tram-unit-118" },
  { at: [3.38, 6.52], hostname: "solar-inv-07" },
  { at: [-99.13, 19.43], hostname: "atm-gw-204" },
  { at: [-3.7, 40.42], hostname: "charger-311" },
  { at: [31.24, 30.04], hostname: "water-plc-6" },
  { at: [-122.33, 47.61], hostname: "cam-gw-18" },
  { at: [-104.99, 39.74], hostname: "silo-ctl-5" },
  { at: [-80.19, 25.76], hostname: "kiosk-mia-02" },
  { at: [-79.38, 43.65], hostname: "hvac-node-7" },
  { at: [-112.07, 33.45], hostname: "solar-inv-21" },
  { at: [-97.14, 49.9], hostname: "grain-ctl-08" },
  { at: [-149.9, 61.22], hostname: "pipeline-gw-2" },
  { at: [-74.07, 4.71], hostname: "gw-cafe-09" },
  { at: [-77.03, -12.05], hostname: "pump-ctl-11" },
  { at: [-58.38, -34.6], hostname: "tram-unit-42" },
  { at: [-60.02, -3.12], hostname: "river-sensor-3" },
  { at: [-34.88, -8.05], hostname: "wind-turbine-14" },
  { at: [-68.15, -16.5], hostname: "mine-gw-07" },
  { at: [2.35, 48.86], hostname: "charger-120" },
  { at: [18.07, 59.33], hostname: "meter-hub-33" },
  { at: [-6.26, 53.35], hostname: "build-runner-2" },
  { at: [23.73, 37.98], hostname: "kiosk-ath-05" },
  { at: [30.52, 50.45], hostname: "line-plc-31" },
  { at: [8.54, 47.38], hostname: "test-rig-beta" },
  { at: [28.98, 41.01], hostname: "tram-unit-77" },
  { at: [46.72, 24.69], hostname: "rig-gw-12" },
  { at: [77.21, 28.61], hostname: "meter-hub-48" },
  { at: [82.93, 55.03], hostname: "pipeline-gw-5" },
  { at: [116.4, 39.9], hostname: "line-plc-57" },
  { at: [121.47, 31.23], hostname: "arm-controller-2" },
  { at: [139.69, 35.68], hostname: "vision-node-04" },
  { at: [106.85, -6.21], hostname: "pump-ctl-19" },
  { at: [120.98, 14.6], hostname: "kiosk-mnl-03" },
  { at: [115.86, -31.95], hostname: "mine-gw-15" },
  { at: [151.21, -33.87], hostname: "charger-402" },
  { at: [-7.59, 33.57], hostname: "solar-inv-33" },
  { at: [38.75, 9.03], hostname: "water-plc-12" },
  { at: [39.28, -6.79], hostname: "pump-ctl-23" },
  { at: [13.23, -8.84], hostname: "rig-gw-44" },
  { at: [18.42, -33.93], hostname: "wind-turbine-27" },
  { at: [-134.42, 58.3], hostname: "dock-ctl-3" },
  { at: [-113.49, 53.55], hostname: "rig-gw-51" },
  { at: [-106.67, 52.13], hostname: "silo-ctl-9" },
  { at: [-123.12, 49.28], hostname: "charger-77" },
  { at: [-73.57, 45.5], hostname: "hvac-node-12" },
  { at: [-63.57, 44.65], hostname: "dock-ctl-7" },
  { at: [-52.71, 47.56], hostname: "wind-turbine-31" },
  { at: [-68.52, 63.75], hostname: "weather-st-4" },
  { at: [-51.72, 64.18], hostname: "weather-st-9" },
  { at: [-21.94, 64.15], hostname: "geo-plant-2" },
  { at: [-4.25, 55.86], hostname: "cold-room-17" },
  { at: [-1.47, 57.15], hostname: "rig-gw-88" },
  { at: [5.32, 60.39], hostname: "fish-farm-6" },
  { at: [24.94, 60.17], hostname: "cold-room-09" },
  { at: [25.47, 65.01], hostname: "mill-plc-3" },
  { at: [30.32, 59.93], hostname: "tram-unit-205" },
  { at: [37.62, 55.75], hostname: "line-plc-64" },
  { at: [60.6, 56.84], hostname: "mine-gw-21" },
  { at: [92.87, 56.01], hostname: "pipeline-gw-8" },
  { at: [104.3, 52.29], hostname: "hydro-ctl-2" },
  { at: [131.9, 43.12], hostname: "dock-ctl-11" },
  { at: [141.35, 43.06], hostname: "cold-room-22" },
  { at: [13.4, 52.52], hostname: "test-rig-gamma" },
];

/**
 * The principals whose logins cross the globe. People open shells, copy files and forward ports;
 * AI agents and the customer's own automations run commands, and fleet-update copies files too.
 * Marco is always refused, so the picture also shows an access policy turning a login away.
 */
export const PRINCIPALS: readonly FleetPrincipal[] = [
  {
    name: "Ana",
    kind: "person",
    login: "root",
    sessions: ["shell", "sftp"],
  },
  {
    name: "Claude Code",
    noun: "agent",
    kind: "claude",
    login: "ops",
    sessions: ["exec"],
  },
  {
    name: "João",
    kind: "person",
    login: "root",
    sessions: ["port forward", "shell"],
  },
  {
    name: "Marco",
    kind: "person",
    login: "root",
    sessions: ["shell"],
    refused: true,
  },
  {
    name: "Codex",
    noun: "agent",
    kind: "openai",
    login: "ops",
    sessions: ["exec"],
  },
  {
    name: "ci-deploy",
    kind: "automation",
    noun: "pipeline",
    login: "deploy",
    sessions: ["exec"],
  },
  {
    name: "Grace",
    kind: "person",
    login: "root",
    sessions: ["sftp", "shell"],
  },
  {
    name: "Gemini CLI",
    noun: "agent",
    kind: "gemini",
    login: "ops",
    sessions: ["exec"],
  },
  {
    name: "fleet-update",
    kind: "automation",
    noun: "playbook",
    login: "ops",
    sessions: ["exec", "sftp"],
  },
  {
    name: "Kenji",
    kind: "person",
    login: "root",
    sessions: ["shell", "port forward"],
  },
];

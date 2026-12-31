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
 * The devices the hero globe draws. Examples only, placed where field fleets tend to be: thick
 * across Europe and North America, then the big cities of Latin America, Asia and the Pacific, and
 * a few in the Middle East and Africa.
 */
export const DEVICES: readonly FleetDevice[] = [
  { at: [13.4, 52.52], hostname: "test-rig-gamma" },
  { at: [9.99, 53.55], hostname: "edge-gateway-01" },
  { at: [8.68, 50.11], hostname: "line-plc-22" },
  { at: [11.58, 48.14], hostname: "arm-controller" },
  { at: [6.96, 50.94], hostname: "cold-room-02" },
  { at: [9.18, 48.78], hostname: "line-plc-31" },
  { at: [7.47, 51.51], hostname: "hvac-node-7" },
  { at: [12.37, 51.34], hostname: "solar-inv-07" },
  { at: [10.0, 48.4], hostname: "test-rig-alpha" },
  { at: [8.8, 53.08], hostname: "dock-ctl-3" },
  { at: [4.9, 52.37], hostname: "edge-gateway-02" },
  { at: [4.48, 51.92], hostname: "dock-ctl-7" },
  { at: [5.47, 51.44], hostname: "vision-node-01" },
  { at: [4.35, 50.85], hostname: "charger-120" },
  { at: [6.13, 49.61], hostname: "meter-hub-15" },
  { at: [8.54, 47.38], hostname: "test-rig-beta" },
  { at: [16.37, 48.21], hostname: "tram-unit-118" },
  { at: [10.75, 59.91], hostname: "sensor-lobby" },
  { at: [18.07, 59.33], hostname: "meter-hub-33" },
  { at: [12.57, 55.68], hostname: "wind-turbine-09" },
  { at: [24.94, 60.17], hostname: "cold-room-09" },
  { at: [5.32, 60.39], hostname: "fish-farm-6" },
  { at: [-0.13, 51.51], hostname: "kiosk-ldn-04" },
  { at: [-2.24, 53.48], hostname: "line-plc-57" },
  { at: [-4.25, 55.86], hostname: "cold-room-17" },
  { at: [-1.47, 57.15], hostname: "rig-gw-88" },
  { at: [-6.26, 53.35], hostname: "build-runner-2" },
  { at: [-1.9, 52.49], hostname: "charger-311" },
  { at: [2.35, 48.86], hostname: "charger-402" },
  { at: [4.84, 45.76], hostname: "pump-ctl-04" },
  { at: [-1.55, 47.22], hostname: "wind-turbine-14" },
  { at: [5.37, 43.3], hostname: "dock-ctl-11" },
  { at: [-3.7, 40.42], hostname: "charger-77" },
  { at: [2.17, 41.39], hostname: "kiosk-bcn-02" },
  { at: [-9.14, 38.72], hostname: "wind-turbine-27" },
  { at: [-8.61, 41.15], hostname: "solar-inv-33" },
  { at: [9.19, 45.46], hostname: "line-plc-64" },
  { at: [12.5, 41.9], hostname: "kiosk-rom-05" },
  { at: [11.34, 44.49], hostname: "arm-controller-2" },
  { at: [21.01, 52.23], hostname: "tram-unit-42" },
  { at: [19.94, 50.06], hostname: "mill-plc-3" },
  { at: [14.44, 50.08], hostname: "line-plc-12" },
  { at: [23.73, 37.98], hostname: "kiosk-ath-05" },
  { at: [28.98, 41.01], hostname: "tram-unit-77" },
  { at: [26.1, 44.43], hostname: "meter-hub-48" },
  { at: [-74.01, 40.71], hostname: "kiosk-nyc-01" },
  { at: [-71.06, 42.36], hostname: "test-rig-delta" },
  { at: [-75.17, 39.95], hostname: "hvac-node-12" },
  { at: [-77.04, 38.91], hostname: "kiosk-dc-03" },
  { at: [-80.19, 25.76], hostname: "kiosk-mia-02" },
  { at: [-84.39, 33.75], hostname: "cold-room-22" },
  { at: [-87.63, 41.88], hostname: "silo-ctl-5" },
  { at: [-83.05, 42.33], hostname: "line-plc-44" },
  { at: [-90.2, 38.63], hostname: "grain-ctl-08" },
  { at: [-93.27, 44.98], hostname: "cold-room-31" },
  { at: [-95.37, 29.76], hostname: "rig-gw-31" },
  { at: [-96.8, 32.78], hostname: "charger-250" },
  { at: [-97.74, 30.27], hostname: "build-runner" },
  { at: [-104.99, 39.74], hostname: "silo-ctl-9" },
  { at: [-112.07, 33.45], hostname: "solar-inv-21" },
  { at: [-115.14, 36.17], hostname: "kiosk-lv-08" },
  { at: [-118.24, 34.05], hostname: "cam-gw-18" },
  { at: [-122.42, 37.77], hostname: "test-rig-omega" },
  { at: [-122.33, 47.61], hostname: "vision-node-04" },
  { at: [-122.68, 45.52], hostname: "charger-19" },
  { at: [-111.89, 40.76], hostname: "mine-gw-07" },
  { at: [-79.38, 43.65], hostname: "hvac-node-3" },
  { at: [-73.57, 45.5], hostname: "cold-room-05" },
  { at: [-123.12, 49.28], hostname: "dock-ctl-9" },
  { at: [-114.07, 51.05], hostname: "kiosk-calgary" },
  { at: [-97.14, 49.9], hostname: "grain-ctl-02" },
  { at: [-99.13, 19.43], hostname: "atm-gw-204" },
  { at: [-100.31, 25.67], hostname: "kiosk-mx-07" },
  { at: [-103.35, 20.67], hostname: "line-plc-19" },
  { at: [-46.63, -23.55], hostname: "gw-agro-12" },
  { at: [-43.17, -22.91], hostname: "kiosk-rio-03" },
  { at: [-49.27, -25.43], hostname: "line-plc-08" },
  { at: [-51.23, -30.03], hostname: "wind-turbine-31" },
  { at: [-47.88, -15.79], hostname: "meter-hub-04" },
  { at: [-38.52, -3.72], hostname: "wind-turbine-19" },
  { at: [-70.66, -33.45], hostname: "gw-mining-03" },
  { at: [-58.38, -34.6], hostname: "tram-unit-205" },
  { at: [-74.07, 4.71], hostname: "gw-cafe-09" },
  { at: [-77.03, -12.05], hostname: "pump-ctl-11" },
  { at: [55.27, 25.2], hostname: "meter-hub-20" },
  { at: [46.72, 24.69], hostname: "rig-gw-12" },
  { at: [34.78, 32.08], hostname: "test-rig-tlv" },
  { at: [31.24, 30.04], hostname: "water-plc-6" },
  { at: [3.38, 6.52], hostname: "solar-inv-09" },
  { at: [36.82, -1.29], hostname: "pump-ctl-19" },
  { at: [28.05, -26.2], hostname: "mine-gw-15" },
  { at: [18.42, -33.93], hostname: "wind-turbine-22" },
  { at: [-7.59, 33.57], hostname: "solar-inv-14" },
  { at: [77.59, 12.97], hostname: "build-runner-3" },
  { at: [72.88, 19.08], hostname: "meter-hub-61" },
  { at: [77.21, 28.61], hostname: "charger-88" },
  { at: [103.82, 1.35], hostname: "build-runner-4" },
  { at: [106.85, -6.21], hostname: "pump-ctl-23" },
  { at: [100.5, 13.76], hostname: "kiosk-bkk-02" },
  { at: [120.98, 14.6], hostname: "kiosk-mnl-03" },
  { at: [114.17, 22.32], hostname: "line-plc-70" },
  { at: [121.47, 31.23], hostname: "arm-controller-5" },
  { at: [116.4, 39.9], hostname: "line-plc-81" },
  { at: [121.57, 25.03], hostname: "test-rig-tpe" },
  { at: [126.98, 37.57], hostname: "line-plc-90" },
  { at: [139.69, 35.68], hostname: "vision-node-08" },
  { at: [135.5, 34.69], hostname: "arm-controller-9" },
  { at: [151.21, -33.87], hostname: "charger-510" },
  { at: [144.96, -37.81], hostname: "vision-node-11" },
  { at: [153.03, -27.47], hostname: "solar-inv-40" },
  { at: [115.86, -31.95], hostname: "mine-gw-21" },
  { at: [174.76, -36.85], hostname: "fish-farm-2" },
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

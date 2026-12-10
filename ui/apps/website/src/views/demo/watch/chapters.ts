import type { Locale } from "@/lib/locale";
import { overlay } from "@/lib/overlay";
import { partsText } from "./chapters.pt-BR";

/**
 * Chapter is one video of the demo: the YouTube video it plays, its length in seconds, the title
 * the chapter list shows for it, and the line shown under the player while it plays.
 */
export interface Chapter {
  video: string;
  seconds: number;
  title: string;
  body: string;
}

/**
 * Part is a group of chapters under one heading. The parts run in the order the demo goes:
 * reaching the devices, who gets in, what stays on record, and running a fleet.
 */
export interface Part {
  title: string;
  chapters: Chapter[];
}

/**
 * parts holds the demo, as the chapters /demo/watch plays in order: how the team reaches the
 * devices, who gets in, what stays on record, and running a fleet.
 */
export const parts: Part[] = [
  {
    title: "Reaching your devices",
    chapters: [
      {
        video: "ZdbRqotPZSU",
        seconds: 123,
        title: "How the gateway works",
        body: "Your devices dial out to ShellHub, so each one has a path to it, even behind NAT or a customer's firewall. Find a device and connect with a standard SSH client.",
      },
      {
        video: "qj7sHjrQBdc",
        seconds: 62,
        title: "Connect your first device",
        body: "Generate the install command, run the agent on the device and accept it in the console. The device is online in about a minute.",
      },
      {
        video: "2f-_9DvpxXY",
        seconds: 107,
        title: "A tour of the console",
        body: "The tabbed workspace for devices, terminal sessions and recordings, and where settings, your account and your preferences live.",
      },
      {
        video: "UHpaCpWoMzE",
        seconds: 70,
        title: "Reach a service behind the device",
        body: "Put a web interface or an API running on the device at a URL, with no port opened on the device's network.",
      },
      {
        video: "qdNMpeRezYc",
        seconds: 99,
        title: "Copy files with SCP and SFTP",
        body: "Upload and download files with the scp and sftp clients you already use, through the same gateway.",
      },
    ],
  },
  {
    title: "Who gets in",
    chapters: [
      {
        video: "DaRlLlP9KzA",
        seconds: 145,
        title: "SSH identities",
        body: "Tie each public key to a person or an API key, give it an expiry, or make it single-use for an automation.",
      },
      {
        video: "IgyitvsPYp0",
        seconds: 91,
        title: "Access policies",
        body: "Decide who reaches which devices, from which source IP, and when to ask for authentication again. A Deny rule blocks access outright.",
      },
    ],
  },
  {
    title: "What stays on record",
    chapters: [
      {
        video: "Eo4a-deZAsw",
        seconds: 76,
        title: "Record and replay sessions",
        body: "Turn on recording for a namespace, then replay any interactive session to see who did what on which device.",
      },
    ],
  },
  {
    title: "Running a fleet",
    chapters: [
      {
        video: "ZtQBRyv8Tgw",
        seconds: 118,
        title: "Manage your team",
        body: "Add people to a namespace with the role they need, Administrator, Operator or Observer, and remove them when they leave.",
      },
      {
        video: "ew8EF7Cs3GM",
        seconds: 86,
        title: "Organize hundreds of devices with tags",
        body: "Tag devices to find them fast and to scope access to a group of them.",
      },
    ],
  },
];

/**
 * chapters lists every chapter of the demo, in the order it plays.
 */
export const chapters: Chapter[] = parts.flatMap((p) => p.chapters);

/**
 * totalMinutes is the demo's length, all chapters together, rounded to whole minutes.
 */
export const totalMinutes = Math.round(
  chapters.reduce((sum, c) => sum + c.seconds, 0) / 60,
);

/**
 * partsIn returns the demo's parts in locale, in the order it plays. A string partsText leaves out,
 * and every locale but pt-BR, keeps the English copy.
 */
export const partsIn = (locale: Locale): Part[] =>
  locale === "pt-BR" ? overlay(parts, partsText) : parts;

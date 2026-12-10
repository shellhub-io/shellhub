import {
  ArrowsRightLeftIcon,
  GlobeAltIcon,
  HomeIcon,
  ShieldCheckIcon,
  SparklesIcon,
} from "@heroicons/react/24/outline";
import { UserIcon as IconUser } from "@heroicons/react/24/outline";
import type { ComponentType, SVGProps } from "react";
import IconClaudeCode from "~icons/simple-icons/claudecode";
import IconGemini from "~icons/simple-icons/googlegemini";
import IconOpenAi from "~icons/simple-icons/openai";
import IconArrowRight from "~icons/ph/arrow-right-duotone";
import IconArrowsClockwise from "~icons/ph/arrows-clockwise-duotone";
import IconBrowser from "~icons/ph/browser-duotone";
import IconChatCircleText from "~icons/ph/chat-circle-text-duotone";
import IconCloud from "~icons/ph/cloud-duotone";
import IconCode from "~icons/ph/code-duotone";
import IconCpu from "~icons/ph/cpu-duotone";
import IconDatabase from "~icons/ph/database-duotone";
import IconDeviceMobile from "~icons/ph/device-mobile-duotone";
import IconFactory from "~icons/ph/factory-duotone";
import IconGauge from "~icons/ph/gauge-duotone";
import IconHardDrives from "~icons/ph/hard-drives-duotone";
import IconHouse from "~icons/ph/house-duotone";
import IconLaptop from "~icons/ph/laptop-duotone";
import IconMagnifyingGlass from "~icons/ph/magnifying-glass-duotone";
import IconNetwork from "~icons/ph/network-duotone";
import IconWifi from "~icons/ph/wifi-high-duotone";
import IconStorefront from "~icons/ph/storefront-duotone";
import IconTerminalWindow from "~icons/ph/terminal-window-duotone";
import IconTreeStructure from "~icons/ph/tree-structure-duotone";
import IconVideoCamera from "~icons/ph/video-camera-duotone";
import IconWarehouse from "~icons/ph/warehouse-duotone";
import type { Locale } from "@/lib/locale";
import { overlay } from "@/lib/overlay";
import type { Art, HeroArtSpec, Visual } from "./visuals";
import { casesText } from "./cases.pt-BR";

type Icon = ComponentType<SVGProps<SVGSVGElement>>;

/**
 * One card of a feature section: its icon, title and text, and the small illustration drawn
 * beside them on a large bento card or under them on a featured grid's first card.
 */
export interface Card {
  icon: Icon;
  title: string;
  art?: Art;
  body: string;
}

/**
 * How a section lays its cards out: bento mixes wide and narrow tiles, featured puts the first
 * card large next to a list of the rest.
 */
export type Grid = "bento" | "featured";

/**
 * A section of cards: the intro over them and the grid that lays them out.
 */
export interface Section {
  grid: Grid;
  eyebrow: string;
  title: string;
  lead?: string;
  cards: Card[];
}

/**
 * One line of a use case: its icon, a title, and a sentence that says what it does.
 */
export interface Point {
  icon: Icon;
  title: string;
  body: string;
}

/**
 * One use case on the use-cases page: the anchor, name, line and icon the menu shows, the
 * problem told as a title and lead with an optional illustration or image, and its points.
 */
export interface Case {
  slug: string;
  name: string;
  menu: string;
  menuIcon: Icon;
  hero: {
    title: string;
    lead: string;
    art?: HeroArtSpec;
    visual?: Visual;
  };
  points: Point[];
}

/**
 * The platform facts under every use case, drawn as one strip near the end of /use-cases. The
 * product page covers the same ground in its own sections, so it does not repeat the strip.
 */
export const platform: { title: string; items: Card[] } = {
  title: "One agent and one server under every solution.",
  items: [
    {
      title: "Reconnects on its own",
      icon: IconArrowsClockwise,
      body: "The agent reconnects on its own, waiting up to two minutes between tries. A device shows online or offline, with when it was last seen.",
    },
    {
      title: "Runs on your hardware",
      icon: IconCpu,
      body: "One static binary on x86 and ARM. Layers for Yocto and Buildroot, a container image, a systemd service and Windows through WSL 2.",
    },
    {
      title: "An API for every operation",
      icon: IconCode,
      body: "Devices, tags, policies, sessions and web endpoints over REST, with an API key.",
    },
    {
      title: "Cloud or self-hosted",
      icon: IconCloud,
      body: "Cloud with nothing to host, the Community edition free on your servers, or Enterprise with SAML single sign-on, an admin console and priority support.",
    },
  ],
};

const fleetShell = {
  title: "A device fails at a customer's site, and you need a shell on it.",
  lead: "Find the unit, open a shell over SSH or from the browser, and see who was on it before you. Nobody opens a port, installs a VPN or drives to the site.",
};

/**
 * The questions the use-cases page answers at its end: the strongest objections a buyer raises
 * across every use case.
 */
export const useCasesFaq: { q: string; a: string }[] = [
  {
    q: "What does the device hold of my credentials?",
    a: "Nothing of your team's. The device holds its own key pair. Your SSH keys, your sign-in and your API keys stay on ShellHub.",
  },
  {
    q: "Can I add devices that are already in the field?",
    a: "Yes. The install script puts the agent on a running Linux device, and the device enrolls like any other.",
  },
  {
    q: "Is ShellHub open source?",
    a: "The Community edition is, under the Apache 2.0 license. Cloud and Enterprise add features on top of it.",
  },
  {
    q: "Does it work with UDP?",
    a: "No. SSH forwards TCP, so a service that speaks only UDP cannot be reached this way.",
  },
  {
    q: "Which editions have web endpoints?",
    a: "Cloud and Enterprise. The Community edition reaches the same services through SSH port forwarding.",
  },
];

/**
 * The use cases, in menu order.
 */
export const cases: Case[] = [
  {
    slug: "remote-access",
    menuIcon: ShieldCheckIcon,
    name: "Connect device fleets",
    menu: "Reach every device you shipped, no inbound ports",
    hero: {
      title: fleetShell.title,
      lead: fleetShell.lead,
      art: {
        team: [
          {
            label: "Your team",
            members: [
              { name: "engineer", icon: IconUser },
              { name: "support", icon: IconUser },
              { name: "field technician", icon: IconUser },
            ],
          },
          {
            label: "Their AI assistants",
            members: [
              { name: "Claude Code", icon: IconClaudeCode },
              { name: "OpenAI", icon: IconOpenAi },
              { name: "Gemini", icon: IconGemini },
            ],
          },
        ],
        layout: "sites",
        sites: [
          { label: "Store 1", icon: IconStorefront, device: "kiosk-mx-07" },
          { label: "Plant", icon: IconFactory, device: "gw-plant-02" },
          { label: "Warehouse", icon: IconWarehouse, device: "gw-wh-01" },
        ],
      },
      visual: {
        kind: "image",
        src: "/device-map.webp",
        alt: "The ShellHub console's device map, with thousands of devices across the Americas and Europe",
      },
    },
    points: [
      {
        icon: IconTerminalWindow,
        title: "SSH to the device by name",
        body: "Your engineers run ssh against the device's name, with the client, the keys and the config they already use. ShellHub checks the key and the policy before the session reaches the device.",
      },
      {
        icon: IconBrowser,
        title: "A shell from the browser",
        body: "Open the device in the console and start the web terminal, with nothing installed on the machine in front of you.",
      },
      {
        icon: IconMagnifyingGlass,
        title: "The device, and what happened last",
        body: "Search the device list by hostname or by the customer's tag, and see whether it is online and when it was last seen.",
      },
    ],
  },
  {
    slug: "network-access",
    menuIcon: ArrowsRightLeftIcon,
    name: "Reach services behind a device",
    menu: "Databases, consoles and controllers on the device's network",
    hero: {
      art: {
        source: "Your laptop",
        layout: "network",
        agent: "gw-plant-02",
        label: "The device's network",
        items: [
          { icon: IconDatabase, label: "Database" },
          { icon: IconBrowser, label: "Web console" },
          { icon: IconCpu, label: "Controller" },
        ],
      },
      title: "The service you need is on a network you cannot reach.",
      lead: "ShellHub forwards a port from your laptop to any host the device can reach, over the device's own connection. No VPN, no routes to agree on, no call to the site's IT.",
    },
    points: [
      {
        icon: IconArrowRight,
        title: "A port on your laptop, a service there",
        body: "Run ssh -L with a local port and the host and port the device can reach. Your client connects to localhost.",
      },
      {
        icon: IconNetwork,
        title: "The device as your proxy",
        body: "Run ssh -D and point your browser or your tool at the SOCKS proxy it opens.",
      },
      {
        icon: IconCode,
        title: "The same forward, opened by a key",
        body: "A job logs in as an API key with its own SSH key and forwards the same ports.",
      },
    ],
  },
  {
    slug: "web-access",
    menuIcon: GlobeAltIcon,
    name: "Put a device's web interface on a URL",
    menu: "A link to any web service on the device or its network",
    hero: {
      art: {
        source: "https://9e107d9d….your-domain",
        layout: "network",
        agent: "gw-mining-03",
        label: "The device's network",
        items: [
          { icon: IconBrowser, label: "Its web UI" },
          { icon: IconVideoCamera, label: "A camera" },
          { icon: IconGauge, label: "A controller" },
        ],
      },
      title: "The device's web interface only opens on the site's network.",
      lead: "ShellHub serves it at a URL your team and your backend can open, over the connection the device already keeps. No port forward on the site's router, no VPN for whoever needs to look.",
    },
    points: [
      {
        icon: IconBrowser,
        title: "A URL from the console",
        body: "Pick the device, give the address and the port of the service, and choose how long the URL lives.",
      },
      {
        icon: IconCode,
        title: "A URL from one API call",
        body: "Your backend creates the endpoint with one POST and reads the device's API through the URL it gets back.",
      },
      {
        icon: IconTreeStructure,
        title: "A URL for every device with a tag",
        body: "List the devices by tag and create an endpoint for each.",
      },
    ],
  },
  {
    slug: "ai-agents",
    menuIcon: SparklesIcon,
    name: "Connect AI agents to your fleet",
    menu: "Give your assistant a shell on every device you shipped",
    hero: {
      art: {
        source: "Your AI agent",
        layout: "sites",
        sites: [
          { label: "Store 1", icon: IconStorefront, device: "kiosk-mx-07" },
          { label: "Store 2", icon: IconStorefront, device: "kiosk-mx-19" },
          { label: "Warehouse", icon: IconWarehouse, device: "gw-wh-01" },
        ],
      },
      title: "Your AI agent could fix the device, but it cannot reach it.",
      lead: "ShellHub gives the assistant a shell on every device you shipped, behind any firewall, as an API key with a policy. It finds its way with the map of the fleet that ShellHub serves over MCP.",
    },
    points: [
      {
        icon: IconChatCircleText,
        title: "Which devices, in what state, who was there",
        body: "Through MCP the assistant lists devices by status, reads a device's details and walks the session history.",
      },
      {
        icon: IconTerminalWindow,
        title: "A shell, as the key, under a policy",
        body: "The assistant opens an SSH session as the API key, with an SSH key the API key owns, and reads the logs, restarts the service, checks the result.",
      },
      {
        icon: IconArrowsClockwise,
        title: "The same fix, every device with the tag",
        body: "What worked on one device, the assistant repeats on the rest: it lists the devices by tag and opens a session on each.",
      },
    ],
  },
  {
    slug: "homelab",
    menuIcon: HomeIcon,
    name: "Reach your homelab",
    menu: "Your machines at home, from anywhere",
    hero: {
      art: {
        source: "You, away from home",
        layout: "network",
        agent: "raspberrypi",
        label: "Your home network",
        items: [
          { icon: IconHardDrives, label: "The NAS" },
          { icon: IconHouse, label: "Smart home" },
          { icon: IconWifi, label: "The router" },
        ],
      },
      title: "Your homelab is behind CGNAT, and you are not at home.",
      lead: "ShellHub reaches the Pi in the closet and the NAS next to it over plain SSH or from a browser. Nothing to open on your router, no dynamic DNS, no VPN to keep running.",
    },
    points: [
      {
        icon: IconDeviceMobile,
        title: "A shell from any browser",
        body: "Open the console, pick the machine and open the web terminal. The machine in front of you needs no SSH client.",
      },
      {
        icon: IconLaptop,
        title: "Plain SSH, by name",
        body: "ssh to the machine by its name, with the client and the keys you already use. scp and sftp work the same way.",
      },
      {
        icon: IconHardDrives,
        title: "The NAS, through the Pi",
        body: "ssh -L forwards a port to the NAS, and ssh -D turns the session into a proxy for your browser.",
      },
    ],
  },
];

/**
 * The use case the use-cases page opens with and the product page shows the device map of:
 * reaching a fleet of devices. Throws at load if the case is ever removed from cases.
 */
const remoteAccess: Case = (() => {
  const found = cases.find((c) => c.slug === "remote-access");
  if (!found) throw new Error("the remote-access use case is missing");
  return found;
})();

/**
 * How the connection works, told once on the use-cases page before the first use case: the
 * agent dials out and the team connects through ShellHub.
 */
export const fleetConnection: {
  title: string;
  lead: string;
  diagram: Extract<Visual, { kind: "diagram" }>;
} = {
  title: "Each device keeps one outbound connection to ShellHub.",
  lead: "The agent dials out on port 443 and keeps that connection open. Your team, your backend and your pipelines connect to ShellHub, and ShellHub carries each session down to the device.",
  diagram: {
    kind: "diagram",
    from: [
      { label: "ana, operator", sub: "ssh ana@acme.gw-mining-03@…" },
      { label: "Your backend or pipeline", sub: "by API, as a key" },
    ],
    gateway: { label: "ShellHub", sub: "identity · policy · record" },
    site: {
      label: "The device's network",
      edge: "NAT, no inbound",
      agent: {
        label: "gw-mining-03",
        sub: "runs the agent, dials out on 443",
      },
      targets: [
        {
          icon: IconTerminalWindow,
          label: "a shell",
          sub: "login ana, by policy",
        },
        {
          icon: IconBrowser,
          label: "localhost:8080",
          sub: "its web interface, at a URL",
        },
        {
          icon: IconCpu,
          label: "10.20.1.31:502",
          sub: "a port on its network",
        },
      ],
    },
  },
};

/**
 * casesIn returns the use cases in locale, in menu order. A string casesText leaves out, and every
 * locale but pt-BR, keeps the English copy.
 */
export const casesIn = (locale: Locale): Case[] =>
  locale === "pt-BR" ? overlay(cases, casesText.cases) : cases;

/**
 * platformIn returns the platform strip in locale, with the same English fallback as casesIn.
 */
export const platformIn = (locale: Locale): typeof platform =>
  locale === "pt-BR" ? overlay(platform, casesText.platform) : platform;

/**
 * useCasesFaqIn returns the use-cases page's questions in locale, with the same English fallback
 * as casesIn.
 */
export const useCasesFaqIn = (locale: Locale): typeof useCasesFaq =>
  locale === "pt-BR" ? overlay(useCasesFaq, casesText.faq) : useCasesFaq;

/**
 * fleetConnectionIn returns the connection told before the first use case in locale, with the same
 * English fallback as casesIn.
 */
export const fleetConnectionIn = (locale: Locale): typeof fleetConnection =>
  locale === "pt-BR"
    ? overlay(fleetConnection, casesText.fleetConnection)
    : fleetConnection;

/**
 * remoteAccessIn returns the remote-access use case in locale, the one the use-cases page opens
 * with and the product page draws the device map of.
 */
export const remoteAccessIn = (locale: Locale): Case =>
  casesIn(locale).find((c) => c.slug === remoteAccess.slug) ?? remoteAccess;

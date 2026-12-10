import type { ComponentType, SVGProps } from "react";
import {
  BoltIcon,
  CommandLineIcon,
  FilmIcon,
  ShieldCheckIcon,
} from "@heroicons/react/24/outline";
import IconBrowser from "~icons/ph/browser-duotone";
import IconBuildings from "~icons/ph/buildings-duotone";
import IconCode from "~icons/ph/code-duotone";
import IconCpu from "~icons/ph/cpu-duotone";
import IconFilmReel from "~icons/ph/film-reel-duotone";
import IconFingerprint from "~icons/ph/fingerprint-duotone";
import IconIdentificationBadge from "~icons/ph/identification-badge-duotone";
import IconLink from "~icons/ph/link-duotone";
import IconFlowArrow from "~icons/ph/flow-arrow-duotone";
import IconListChecks from "~icons/ph/list-checks-duotone";
import IconPlugsConnected from "~icons/ph/plugs-connected-duotone";
import IconRobot from "~icons/ph/robot-duotone";
import IconShieldCheck from "~icons/ph/shield-check-duotone";
import IconTerminalWindow from "~icons/ph/terminal-window-duotone";
import IconTreeStructure from "~icons/ph/tree-structure-duotone";
import type { Card, Section } from "@/views/solutions/cases";
import type { Locale } from "@/lib/locale";
import { overlay } from "@/lib/overlay";
import { productText } from "./features.pt-BR";

/**
 * What a band card draws beside its text: the replay of a recorded session, or the AI clients
 * reaching the fleet through the MCP server.
 */
export type Illustration = "session-replay" | "mcp";

/**
 * One feature card. illustration and facts are read only on the first card of a band group,
 * which draws them beside its text.
 */
export type FeatureCard = Card & {
  illustration?: Illustration;
  facts?: string[];
};

interface GroupBase {
  slug: string;
  name: string;
  menu: string;
  menuIcon: ComponentType<SVGProps<SVGSVGElement>>;
}

/**
 * One group of features on the product page: the anchor the menu links to, the name, line and
 * icon the menu shows, and the section the page draws. layout picks how: cards lays the section
 * out in its grid, under the Connect line diagram when diagram is set; band draws the first card
 * wide, with its illustration and facts, and the rest as cards below it.
 */
export type FeatureGroup = GroupBase &
  (
    | {
        layout: "cards";
        diagram?: boolean;
        section: Omit<Section, "cards"> & { cards: FeatureCard[] };
      }
    | {
        layout: "band";
        section: Omit<Section, "cards" | "grid"> & { cards: FeatureCard[] };
      }
  );

/**
 * The product page's hero and closing.
 */
export const product = {
  title: "An SSH gateway for devices you cannot reach directly.",
  lead: "Each device runs a small agent that dials out to ShellHub. Your team connects to ShellHub with the tools it already uses, and every session is decided by identity and policy and kept on file.",
  closing: {
    title: "Everything your team needs to reach the fleet, in one gateway.",
    lead: "Free to start on Cloud, with three devices. Or run the open-source Community edition yourself.",
  },
};

/**
 * The product page's groups of features, in page order.
 */
const featureGroups: FeatureGroup[] = [
  {
    slug: "connect",
    menuIcon: CommandLineIcon,
    name: "Connect",
    menu: "SSH, a web terminal, ports and URLs, on any platform",
    layout: "cards",
    diagram: true,
    section: {
      grid: "featured",
      eyebrow: "Connect",
      title: "Reach the device the way you already work.",
      lead: "The agent dials out and keeps one connection open. No port is open on the device, sitting on its network grants nothing, and every way in goes through that connection.",
      cards: [
        {
          title: "Native SSH",
          art: "ssh-config",
          icon: IconTerminalWindow,
          body: "Each device answers at login@namespace.device@server. OpenSSH, PuTTY, scp and sftp work with nothing installed on the laptop.",
        },
        {
          title: "Web terminal",
          icon: IconBrowser,
          body: "A shell on the device from the console, with no SSH client on the machine in front of you.",
        },
        {
          title: "Port forwarding",
          icon: IconPlugsConnected,
          body: "ssh -L and ssh -D reach any host and port the device can reach. The reverse direction is refused.",
        },
        {
          title: "Web endpoints",
          icon: IconLink,
          body: "A URL for a web service on the device or on its network, with a lifetime you set. Cloud and Enterprise.",
        },
        {
          title: "Runs on your devices",
          icon: IconCpu,
          body: "One static binary on x86 and ARM, down to older Raspberry Pi boards. Build it into the image with Yocto or Buildroot, run it in Docker or Podman, as a systemd service or a snap, or on Windows through WSL 2.",
        },
      ],
    },
  },
  {
    slug: "control",
    menuIcon: ShieldCheckIcon,
    name: "Control",
    menu: "Zero trust access by identity, policy and sign-in",
    layout: "cards",
    section: {
      grid: "bento",
      eyebrow: "Control",
      title: "Decide who gets in, before they reach the device.",
      lead: "Zero trust from the first login. Access is default deny, every login names a person or an API key, and a policy has to allow it.",
      cards: [
        {
          title: "SSH identities",
          art: "keys",
          icon: IconFingerprint,
          body: "Every key belongs to a member or to an API key. The first time a key connects, the terminal hands its owner a link to add it to their identities. Revoke it in one place.",
        },
        {
          title: "Access policies",
          icon: IconShieldCheck,
          body: "A policy names who, which devices by tag, which unix logins, from which addresses, and whether to ask for a fresh sign-in first. A policy on a tag covers every device that carries it, including the ones enrolled tomorrow, and a deny wins over any allow.",
        },
        {
          title: "Single sign-on and MFA",
          icon: IconIdentificationBadge,
          body: "SAML single sign-on on Enterprise, and TOTP multi-factor authentication on Cloud and Enterprise.",
        },
        {
          title: "A namespace per customer",
          art: "namespaces",
          icon: IconBuildings,
          body: "Keep each customer, or each product line, in a namespace of its own, with its own members, policies and keys. Nothing crosses between them, and roles go from observer, who reads, to owner.",
        },
      ],
    },
  },
  {
    slug: "record",
    menuIcon: FilmIcon,
    name: "Record",
    menu: "Every session on file, recorded on the server",
    layout: "band",
    section: {
      eyebrow: "Record",
      title: "Know what happened on every device.",
      cards: [
        {
          title: "Session recording",
          icon: IconFilmReel,
          body: "ShellHub records the whole terminal of every interactive SSH session: what was typed, what came back, and when. Available on Cloud and Enterprise.",
          illustration: "session-replay",
          facts: [
            "The server does the recording, and each namespace can switch it off.",
            "Play it back in the console.",
            "Only members whose role has the replay permission can watch it.",
            "Download the asciinema file and play it with the asciinema CLI.",
          ],
        },
        {
          title: "Session history",
          icon: IconListChecks,
          body: "Every login is on file: who connected, as which person or API key, to which device, from where, when, and for how long.",
        },
        {
          title: "Session events",
          icon: IconFlowArrow,
          body: "Each session keeps a timeline of what happened: the connection and where it came from, the login, the terminal and the shell it opened, and the close. The timeline stays after the session ends.",
        },
      ],
    },
  },
  {
    slug: "automate",
    menuIcon: BoltIcon,
    name: "Automate",
    menu: "MCP for AI agents, the API, Ansible and CI",
    layout: "band",
    section: {
      eyebrow: "Automate",
      title: "Run the fleet without a person in the loop.",
      lead: "Inventory and access work through the same rules your team uses.",
      cards: [
        {
          title: "MCP server",
          icon: IconRobot,
          body: "Point Claude Code, Codex, Cursor or any MCP client at /mcp. The assistant lists devices, reads sessions, renames, accepts or removes devices, with the permissions of the API key you give it. Every edition.",
          illustration: "mcp",
        },
        {
          title: "REST API",
          icon: IconCode,
          body: "Devices, tags, policies, sessions and web endpoints over REST, with an API key that has its own role and end date. A CI step uses the same key over plain SSH, under a policy that limits it to the devices it should touch.",
        },
        {
          title: "Ansible",
          icon: IconTreeStructure,
          body: "The shellhub.core inventory plugin lists the accepted devices and groups them by tag, so a play runs against a tag instead of a list of addresses.",
        },
      ],
    },
  },
];

/**
 * productIn returns the product page's hero and closing in locale. A string productText leaves
 * out, and every locale but pt-BR, keeps the English copy.
 */
export const productIn = (locale: Locale): typeof product =>
  locale === "pt-BR" ? overlay(product, productText.product) : product;

/**
 * featureGroupsIn returns the product page's groups of features in locale, in page order. A string
 * productText leaves out, and every locale but pt-BR, keeps the English copy.
 */
export const featureGroupsIn = (locale: Locale): FeatureGroup[] =>
  locale === "pt-BR"
    ? overlay(featureGroups, productText.groups)
    : featureGroups;

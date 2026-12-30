import {
  HomeIcon,
  KeyIcon,
  Cog6ToothIcon,
  UsersIcon,
  SparklesIcon,
  CpuChipIcon,
  CommandLineIcon,
  LockClosedIcon,
  GlobeAltIcon,
  ShieldExclamationIcon,
  ServerStackIcon,
  ShieldCheckIcon,
  FingerPrintIcon,
  ClockIcon,
  CubeIcon,
} from "@heroicons/react/24/outline";
import { getConfig } from "@/env";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useNamespaceLegacy } from "@/hooks/useNamespaceLegacy";

/**
 * A navigation icon as a component, so the sidebar and the command palette can each draw it at
 * their own size.
 */
export type NavIcon = typeof HomeIcon;

/**
 * One navigation link, as the sidebar, the admin page picker and the command palette list it.
 * premium marks a page that needs a paid edition, beta one still in preview, and end one that is not
 * current while a page under it is.
 */
export interface NavItem {
  to: string;
  end?: boolean;
  label: string;
  icon: NavIcon;
  premium?: boolean;
  beta?: boolean;
}

/**
 * A group of sidebar links, under a heading when it has a title. A group of one link goes without,
 * since a heading over a single link names nothing the link does not. The sidebar keys each group
 * by its first link, so no link may open two groups.
 */
export interface NavSection<T extends { to: string } = NavItem> {
  title?: string;
  items: T[];
}

/**
 * The title of the section that links to route, or undefined when that section has no title or no
 * section links there.
 */
export function navSectionTitle(
  sections: NavSection<{ to: string }>[],
  route: string,
): string | undefined {
  return sections.find((section) =>
    section.items.some((item) => item.to === route),
  )?.title;
}

/**
 * Every page the sections lead to, in sidebar order.
 */
export function sectionLinks(sections: NavSection[]): NavItem[] {
  return sections.flatMap((section) => section.items);
}

function buildSections(
  isNewNamespace: boolean,
  canConnect: boolean,
  canManagePolicies: boolean,
): NavSection[] {
  const config = getConfig();

  const resources: NavItem[] = [
    {
      to: "/devices",
      label: "Devices",
      icon: CpuChipIcon,
    },
  ];

  if (!isNewNamespace) {
    resources.push({
      to: "/sessions",
      label: "Sessions",
      icon: CommandLineIcon,
    });
  }

  if (config.webEndpoints && canConnect) {
    resources.push({
      to: "/web-endpoints",
      label: "Web Endpoints",
      icon: GlobeAltIcon,
      beta: true,
      premium: true,
    });
  }

  const security: NavItem[] = isNewNamespace
    ? [
        {
          to: "/sessions",
          label: "Sessions",
          icon: CommandLineIcon,
        },
        {
          to: "/access-policies",
          label: "Access Policies",
          icon: ShieldCheckIcon,
        },
        {
          to: "/ssh-identities",
          label: "SSH Identities",
          icon: FingerPrintIcon,
        },
      ]
    : [
        {
          to: "/sshkeys/public-keys",
          label: "Public Keys",
          icon: KeyIcon,
        },
        {
          to: "/firewall-rules",
          label: "Firewall Rules",
          icon: ShieldExclamationIcon,
          premium: true,
        },
        {
          to: "/secure-vault",
          label: "Secure Vault",
          icon: LockClosedIcon,
        },
      ];

  const containers: NavItem[] = [
    { to: "/containers/hosts", label: "Hosts", icon: ServerStackIcon },
    { to: "/containers", end: true, label: "Containers", icon: CubeIcon },
  ];

  if (canManagePolicies) {
    containers.push(
      {
        to: "/container-policies",
        label: "Access Policies",
        icon: LockClosedIcon,
      },
      {
        to: "/container-activity",
        label: "Activity",
        icon: ClockIcon,
      },
    );
  }

  return [
    {
      items: [
        {
          to: "/dashboard",
          label: "Dashboard",
          icon: HomeIcon,
        },
      ],
    },
    {
      title: "Resources",
      items: resources,
    },
    {
      title: "SSH",
      items: security,
    },
    ...(isNewNamespace ? [{ title: "Containers", items: containers }] : []),
    {
      title: "Management",
      items: [
        {
          to: "/team",
          label: "Team",
          icon: UsersIcon,
        },
        {
          to: "/ai",
          label: "MCP",
          icon: SparklesIcon,
          beta: true,
        },
        {
          to: "/settings",
          label: "Settings",
          icon: Cog6ToothIcon,
        },
      ],
    },
  ];
}

/**
 * The navigation sections for the current namespace. Whether it is legacy decides which security
 * pages exist and whether there is a Containers section at all, and the current role decides whether web
 * endpoints and the containers' Access Policies and Activity pages are offered.
 */
export function useNavSections(): NavSection[] {
  const isNewNamespace = useNamespaceLegacy() !== true;
  const canConnect = useHasPermission("DeviceConnect");
  const canManagePolicies = useHasPermission("AccessPolicyManage");
  return buildSections(isNewNamespace, canConnect, canManagePolicies);
}

/**
 * navSectionTitle over the current namespace's sidebar, whose sections follow whether the namespace is legacy.
 */
export function useNavSectionTitle(route: string): string | undefined {
  return navSectionTitle(useNavSections(), route);
}

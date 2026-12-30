import { useQuery } from "@tanstack/react-query";
import { useEffect } from "react";
import { paginatedQueryOptions } from "@/api/pagination";
import { getSessions, getSessionsQueryKey } from "@/client";
import { useAccessPolicies } from "@/hooks/useAccessPolicyRequests";
import { useDevices } from "@/hooks/useDevices";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useNamespaceLegacy } from "@/hooks/useNamespaceLegacy";
import { useCurrentNamespace, useStats } from "@/hooks/useNamespaceRequests";
import { useTags } from "@/hooks/useTagRequests";
import { useAuthStore } from "@/stores/authStore";
import { useMissionsStore } from "@/stores/missionsStore";
import { propertyFilter, toBase64Json } from "@/utils/encoding";

const RECHECK_MS = 30_000;
const SESSIONS_READ = 100;
const NONE: string[] = [];

/**
 * One thing to try in ShellHub: what to do, a line about it, and where it is done.
 */
export interface Mission {
  id: string;
  title: string;
  more: string;
  action: string;
  to: string;
  done: boolean;
}

/**
 * The missions of the current namespace, which mark themselves from what the server already
 * knows: its devices, sessions, tags, policies and members. Deciding who gets in is left out of a
 * legacy namespace, which has no policies. missions is empty for a member who could not do them,
 * and ready is false until everything they are read from has loaded. One seen done is remembered in
 * this browser, so it does not come undone. The sessions are read again every thirty seconds while
 * a mission waits for one.
 */
export function useMissions(): { missions: Mission[]; ready: boolean } {
  const tenant = useAuthStore((s) => s.tenant) ?? "";
  const canManage = useHasPermission("AccessPolicyManage");
  const legacy = useNamespaceLegacy();
  const { namespace } = useCurrentNamespace();
  const { stats } = useStats();
  const { tags, isLoading: tagsLoading } = useTags();
  const { policies, isLoading: policiesLoading } = useAccessPolicies({
    enabled: legacy === false,
  });
  const { devices } = useDevices({ status: "accepted", perPage: 1 });
  const remembered = useMissionsStore((s) => s.done[tenant]) ?? NONE;
  const remember = useMissionsStore((s) => s.remember);
  const waitsForSession =
    !remembered.includes("terminal") || !remembered.includes("ssh");
  const { data: sessionsPage } = useQuery({
    ...paginatedQueryOptions(getSessions, getSessionsQueryKey, {
      query: {
        page: 1,
        per_page: SESSIONS_READ,
        filter: toBase64Json([propertyFilter("authenticated", "bool", true)]),
      },
    }),
    refetchInterval: waitsForSession ? RECHECK_MS : false,
  });
  const sessions = sessionsPage?.data ?? [];
  const device = devices[0] ? `/devices/${devices[0].uid}` : "/devices/add";

  const ready =
    legacy !== undefined &&
    !!namespace &&
    !!stats &&
    !!sessionsPage &&
    !tagsLoading &&
    !policiesLoading;

  const happened: Record<string, boolean> = {
    device: (stats?.registered_devices ?? 0) > 0,
    terminal: sessions.some((session) => session.web),
    ssh: sessions.some((session) => !session.web),
    tag: tags.length > 0,
    team: (namespace?.members?.length ?? 0) > 1,
    policy: policies.length > 1,
  };
  const proven = Object.keys(happened)
    .filter((id) => happened[id])
    .join();

  useEffect(() => {
    if (ready && proven) remember(tenant, proven.split(","));
  }, [ready, proven, remember, tenant]);

  if (!canManage) return { missions: [], ready };

  const missions = [
    {
      id: "device",
      title: "Add your first device",
      more: "One command and it's in.",
      action: "Add it",
      to: "/devices/add",
    },
    {
      id: "terminal",
      title: "Open a terminal in the browser",
      more: "Pick a device that is online and press Connect.",
      action: "Pick one",
      to: "/devices",
    },
    {
      id: "ssh",
      title: "Connect from your own terminal",
      more: "The page of each device has the ssh command to copy.",
      action: "Get the command",
      to: device,
    },
    {
      id: "tag",
      title: "Tag a device",
      more: "Tags group devices, and policies can use them.",
      action: "Tag it",
      to: device,
    },
    {
      id: "team",
      title: "Invite someone",
      more: "They get their own login. No more shared passwords.",
      action: "Invite",
      to: "/team",
    },
    ...(legacy
      ? []
      : [
          {
            id: "policy",
            title: "Decide who gets in",
            more: "Say who can open which devices, and as which user.",
            action: "Decide",
            to: "/access-policies/new",
          },
        ]),
  ].map((mission) => ({
    ...mission,
    done: happened[mission.id] || remembered.includes(mission.id),
  }));

  return { missions, ready };
}

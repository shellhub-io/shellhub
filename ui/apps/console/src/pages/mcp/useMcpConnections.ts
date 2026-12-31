import { useQuery } from "@tanstack/react-query";
import { paginatedQueryOptions } from "@/api/pagination";
import {
  apiKeyList,
  apiKeyListQueryKey,
  type AccessPolicy,
  type ApiKey,
} from "@/client";
import { useAccessPolicies } from "@/hooks/useAccessPolicyRequests";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useCommandsAvailable } from "@/hooks/useNamespaceLegacy";
import { useApiKeySshIdentities } from "@/hooks/useSSHIdentityRequests";
import { runsCommands } from "./mcpReach";

/**
 * A connection with what it takes to tell where it runs commands. policiesKnown is false while the
 * policies load, when they fail to, and for a role that may not list them.
 */
export interface ConnectionView {
  connection: ApiKey;
  policies: AccessPolicy[];
  commandsAvailable: boolean;
  policiesKnown: boolean;
}

/**
 * The namespace's first hundred MCP connections, and in context what a ConnectionView needs beside
 * the connection.
 */
export function useMcpConnections() {
  const { data, isLoading, error } = useQuery(
    paginatedQueryOptions(apiKeyList, apiKeyListQueryKey, {
      query: { page: 1, per_page: 100, type: "mcp" },
    }),
  );
  const listsPolicies = useHasPermission("AccessPolicyManage");
  const {
    policies,
    isLoading: policiesLoading,
    error: policiesError,
  } = useAccessPolicies({ enabled: listsPolicies });
  const commandsAvailable = useCommandsAvailable();

  return {
    connections: data?.data ?? [],
    isLoading,
    error,
    policiesError,
    context: {
      policies,
      commandsAvailable,
      policiesKnown:
        listsPolicies &&
        commandsAvailable &&
        !policiesLoading &&
        !policiesError,
    },
  };
}

/**
 * Whether a connection runs commands and how many SSH keys it holds. known is false while either
 * the policies or the keys cannot be told, when runs may be false for a connection that does.
 */
export function useConnectionCommands({
  connection,
  policies,
  commandsAvailable,
  policiesKnown,
}: ConnectionView) {
  const listsKeys = useHasPermission("SSHIdentityManage");
  const { identities, isLoading, error } = useApiKeySshIdentities(
    connection.name,
    commandsAvailable && listsKeys,
  );
  const keys = identities.length;
  const keysKnown = listsKeys && !isLoading && !error;

  return {
    keys,
    keysKnown,
    runs: commandsAvailable && runsCommands(connection, policies, keys),
    known: policiesKnown && keysKnown,
  };
}

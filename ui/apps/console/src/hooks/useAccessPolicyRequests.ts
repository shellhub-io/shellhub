import { useMutation, useQuery } from "@tanstack/react-query";
import {
  createAccessPolicyMutation,
  listAccessPoliciesOptions,
  type AccessPolicy,
} from "@/client";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";

/**
 * The namespace's access policies. Returns an empty array rather than undefined while loading,
 * so a caller can map over it without a guard. Idle, with no error, when enabled is false.
 */
export function useAccessPolicies({
  enabled = true,
}: { enabled?: boolean } = {}) {
  const result = useQuery({ ...listAccessPoliciesOptions(), enabled });

  const policies: AccessPolicy[] = result.data ?? [];

  return {
    policies,
    isLoading: result.isLoading,
    error: result.error,
  };
}

/**
 * Creates an access policy and refreshes every access policy list once it exists.
 */
export function useCreateAccessPolicy() {
  const invalidatePolicies = useInvalidateByIds("listAccessPolicies");

  return useMutation({
    ...createAccessPolicyMutation(),
    onSuccess: invalidatePolicies,
  });
}

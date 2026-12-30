import { useMutation } from "@tanstack/react-query";
import { useState, type SubmitEvent } from "react";
import {
  updateAccessPolicyMutation,
  type AccessPolicy,
  type AccessPolicyRequest,
} from "@/client";
import { useCreateAccessPolicy } from "@/hooks/useAccessPolicyRequests";
import { useApiKeys } from "@/hooks/useApiKeyRequests";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import {
  useCurrentNamespace,
  type NamespaceMember,
} from "@/hooks/useNamespaceRequests";
import { useResetOnOpen } from "@/hooks/useResetOnOpen";
import { useTags } from "@/hooks/useTagRequests";
import { roleSubjectCount as countRoleSubject } from "./subjectCount";

type SubjectType = "all-members" | "role" | "user" | "api-key";

/** Whether a policy reaches every device or the ones carrying any of its tags. */
export type FilterOption = "all" | "tags";

/** The most tags a policy may name. */
export const MAX_POLICY_TAGS = 3;

/** The logins of a policy that covers any login. */
export const ANY_LOGIN = ["*"];

/** Whether a policy with these logins covers any login. */
export function isAnyLogin(v: string[]): boolean {
  return v.length === 1 && v[0] === "*";
}

/** How often a policy may ask for re-authentication, by its period in seconds. */
export const REAUTH_PERIODS: { value: number | null; label: string }[] = [
  { value: null, label: "Every session" },
  { value: 3600, label: "Every hour" },
  { value: 43200, label: "Every 12 hours" },
  { value: 86400, label: "Every 24 hours" },
  { value: 604800, label: "Every 7 days" },
];

/** The label of a period, "Every session" for one not on the list. */
export function reauthPeriodLabel(value: number | null): string {
  return (
    REAUTH_PERIODS.find((p) => p.value === value)?.label ?? "Every session"
  );
}

/**
 * The state of the form that creates or edits an access policy, whatever draws it: the fields, the
 * options they choose from, whether it can be saved, and the save itself. It starts from
 * editPolicy, or empty without one, each time open turns true, and calls onSaved once the server
 * has the policy. A refusal is left in error. Re-authentication does not apply to an API key, so
 * it is neither offered nor sent for one.
 */
export function usePolicyForm({
  open,
  editPolicy,
  onSaved,
}: {
  open: boolean;
  editPolicy: AccessPolicy | null;
  onSaved: () => void;
}) {
  const { namespace } = useCurrentNamespace();
  const { tags: allTagObjects } = useTags();
  const allTags = allTagObjects.map((t) => t.name);
  const invalidatePolicies = useInvalidateByIds("listAccessPolicies");
  const createPolicy = useCreateAccessPolicy();
  const updatePolicy = useMutation({
    ...updateAccessPolicyMutation(),
    onSuccess: invalidatePolicies,
  });
  const isEdit = !!editPolicy;

  const members = (namespace?.members ?? []).filter(
    (m): m is NamespaceMember => !!m.id && !!m.role && !!m.email,
  );
  const apiKeys = useApiKeys();
  const roleSubjectCount = (role: string) =>
    countRoleSubject({ role, members });

  const [name, setName] = useState("");
  const [action, setAction] = useState<"allow" | "deny">("allow");
  const [subjectType, setSubjectType] = useState<SubjectType>("all-members");
  const [roleValue, setRoleValue] = useState<string>("administrator");
  const [userValue, setUserValue] = useState<string>("");
  const [apiKeyValue, setApiKeyValue] = useState<string>("");
  const [filterOption, setFilterOption] = useState<FilterOption>("all");
  const [selectedTags, setSelectedTags] = useState<string[]>([]);
  const [logins, setLogins] = useState<string[]>(ANY_LOGIN);
  const [sourceIP, setSourceIP] = useState<string[]>([]);
  const [sourceIpDraftError, setSourceIpDraftError] = useState(false);
  const [sourceIpKey, setSourceIpKey] = useState(0);
  const [requireReauth, setRequireReauth] = useState(false);
  const [reauthPeriod, setReauthPeriod] = useState<number | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useResetOnOpen(open, () => {
    const filterInit: FilterOption =
      !editPolicy || editPolicy.filter.all ? "all" : "tags";
    const editValue = editPolicy?.subject.value ?? "";

    const subjInit: SubjectType = editPolicy?.subject.type ?? "all-members";

    setName(editPolicy?.name ?? "");
    setAction(editPolicy?.action ?? "allow");
    setSubjectType(subjInit);
    setApiKeyValue(editPolicy?.subject.type === "api-key" ? editValue : "");
    setRoleValue(
      editPolicy?.subject.type === "role"
        ? editPolicy.subject.value
        : "administrator",
    );
    setUserValue(editPolicy?.subject.type === "user" ? editValue : "");
    setFilterOption(filterInit);
    setSelectedTags(
      editPolicy && filterInit === "tags"
        ? editPolicy.filter.tags.map((t) => t.name)
        : [],
    );
    setLogins(editPolicy?.logins ?? ANY_LOGIN);
    setSourceIP(editPolicy?.source_ip ?? []);
    setSourceIpDraftError(false);
    setSourceIpKey((k) => k + 1);
    setRequireReauth(editPolicy?.require_reauth ?? false);
    setReauthPeriod(editPolicy?.reauth_period ?? null);
    setSubmitting(false);
    setError(null);
  });

  const buildSubject = (): AccessPolicyRequest["subject"] => {
    if (subjectType === "role") return { type: "role", value: roleValue };
    if (subjectType === "user") return { type: "user", value: userValue };
    if (subjectType === "api-key")
      return { type: "api-key", value: apiKeyValue };
    return { type: "all-members", value: "" };
  };
  const subject = buildSubject();
  const buildFilter = (): AccessPolicyRequest["filter"] =>
    filterOption === "all" ? { all: true } : { tags: selectedTags };
  const canReauthenticate = (type: typeof subjectType) => type !== "api-key";
  const reauthApplies = canReauthenticate(subjectType);

  const confirmDisabled =
    !name.trim() ||
    (subjectType === "user" && !userValue) ||
    (subjectType === "api-key" && !apiKeyValue) ||
    (filterOption === "tags" &&
      (selectedTags.length === 0 || selectedTags.length > MAX_POLICY_TAGS)) ||
    logins.length === 0 ||
    sourceIpDraftError;

  const isBroad =
    action === "allow" &&
    subjectType === "all-members" &&
    isAnyLogin(logins) &&
    filterOption === "all";

  const handleSubmit = async (e?: SubmitEvent) => {
    e?.preventDefault();
    if (confirmDisabled) return;
    setError(null);
    setSubmitting(true);
    const body: AccessPolicyRequest = {
      name: name.trim(),
      action,
      subject,
      filter: buildFilter(),
      logins,
      source_ip: sourceIP,
      require_reauth: reauthApplies && requireReauth,
      reauth_period: reauthApplies && requireReauth ? reauthPeriod : null,
    };
    try {
      if (isEdit && editPolicy) {
        await updatePolicy.mutateAsync({ path: { id: editPolicy.id }, body });
      } else {
        await createPolicy.mutateAsync({ body });
      }
      onSaved();
    } catch (err: unknown) {
      setError(
        err instanceof Error
          ? err.message
          : `Failed to ${isEdit ? "update" : "create"} access policy`,
      );
    } finally {
      setSubmitting(false);
    }
  };

  return {
    name,
    setName,
    action,
    setAction,
    subjectType,
    setSubjectType,
    roleValue,
    setRoleValue,
    userValue,
    setUserValue,
    apiKeyValue,
    setApiKeyValue,
    filterOption,
    setFilterOption,
    selectedTags,
    setSelectedTags,
    logins,
    setLogins,
    sourceIP,
    setSourceIP,
    sourceIpKey,
    requireReauth,
    setRequireReauth,
    reauthPeriod,
    setReauthPeriod,
    setSourceIpDraftError,
    submitting,
    error,
    isEdit,
    members,
    apiKeys,
    allTags,
    roleSubjectCount,
    subject,
    reauthApplies,
    confirmDisabled,
    isBroad,
    handleSubmit,
  };
}

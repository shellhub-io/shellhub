import {
  KeyIcon,
  ShieldCheckIcon,
  UserIcon,
  UsersIcon,
} from "@heroicons/react/24/outline";
import { useState } from "react";
import type { ContainerPolicySubject } from "@/client";
import { useApiKeys } from "@/hooks/useApiKeyRequests";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { usePrincipalName } from "@/hooks/usePrincipalName";
import { PickerBox, PickerPill, PickerRow, PolicyLabel } from "./formParts";
import { pickerTabClass } from "./policyStyles";
import { POLICY_SUBJECT_ROLES, roleSubjectCount } from "./subjects";

const PILL_ICON = "w-3.5 h-3.5";
const ROW_ICON = "w-4 h-4";

const TABS = [
  { type: "role", label: "Roles" },
  { type: "user", label: "Members" },
  { type: "api-key", label: "API keys" },
] as const;

type Tab = (typeof TABS)[number]["type"];

/**
 * The field that picks who a policy applies to: every member, a role, one member or one API key. With
 * manyRoles more than one role can be picked, and the last one stays until something else is.
 */
export default function SubjectPicker({
  value,
  onChange,
  manyRoles = false,
}: {
  value: ContainerPolicySubject;
  onChange: (subject: ContainerPolicySubject) => void;
  manyRoles?: boolean;
}) {
  const { namespace } = useCurrentNamespace();
  const apiKeys = useApiKeys();
  const principalName = usePrincipalName();
  const members = (namespace?.members ?? []).filter((m) => m.id && m.email);
  const [browsing, setBrowsing] = useState<Tab | null>(null);
  const tab = browsing ?? (value.type === "all-members" ? "role" : value.type);

  const isPicked = (type: ContainerPolicySubject["type"], id: string) =>
    value.type === type && value.values.includes(id);
  const [only = ""] = value.values;

  const trigger =
    value.type === "all-members" ? (
      <PickerPill icon={<UsersIcon className={PILL_ICON} />}>
        All members
      </PickerPill>
    ) : value.type === "role" ? (
      <>
        {value.values.map((role) => (
          <PickerPill
            key={role}
            icon={<ShieldCheckIcon className={PILL_ICON} />}
            count={roleSubjectCount({ role, members })}
          >
            {role}
          </PickerPill>
        ))}
      </>
    ) : value.type === "api-key" ? (
      <PickerPill icon={<KeyIcon className={PILL_ICON} />}>
        {principalName({ kind: "api-key", id: only }) ?? only}
      </PickerPill>
    ) : (
      <PickerPill icon={<UserIcon className={PILL_ICON} />}>
        {principalName({ kind: "user", id: only }) ?? only}
      </PickerPill>
    );

  return (
    <div>
      <PolicyLabel hint="Who the policy applies to.">Subject</PolicyLabel>
      <PickerBox trigger={trigger}>
        {(close) => {
          const pick = (type: ContainerPolicySubject["type"], id?: string) => {
            onChange({ type, values: id === undefined ? [] : [id] });
            setBrowsing(null);
            close();
          };
          const toggleRole = (role: string) => {
            const picked = value.type === "role" ? value.values : [];
            const next = POLICY_SUBJECT_ROLES.filter((r) =>
              r === role ? !picked.includes(r) : picked.includes(r),
            );
            if (next.length > 0) onChange({ type: "role", values: next });
          };

          return (
            <div className="p-2">
              <PickerRow
                icon={<UsersIcon className={ROW_ICON} />}
                label="All members"
                meta={<span className="text-text-muted">everyone</span>}
                selected={value.type === "all-members"}
                onClick={() => pick("all-members")}
              />
              <div className="flex gap-1 px-1 py-2">
                {TABS.map(({ type, label }) => (
                  <button
                    key={type}
                    type="button"
                    className={pickerTabClass(tab === type)}
                    onClick={() => setBrowsing(type)}
                  >
                    {label}
                  </button>
                ))}
              </div>
              <div className="max-h-56 overflow-y-auto">
                {tab === "role" &&
                  POLICY_SUBJECT_ROLES.map((role) => (
                    <PickerRow
                      key={role}
                      icon={<ShieldCheckIcon className={ROW_ICON} />}
                      label={role}
                      meta={
                        <>
                          <UsersIcon className={PILL_ICON} />{" "}
                          {roleSubjectCount({ role, members })}
                        </>
                      }
                      selected={isPicked("role", role)}
                      onClick={() =>
                        manyRoles ? toggleRole(role) : pick("role", role)
                      }
                    />
                  ))}
                {tab === "user" &&
                  members.map((m) => (
                    <PickerRow
                      key={m.id}
                      icon={<UserIcon className={ROW_ICON} />}
                      label={m.email}
                      selected={isPicked("user", m.id ?? "")}
                      onClick={() => pick("user", m.id)}
                    />
                  ))}
                {tab === "api-key" &&
                  apiKeys.map((key) => (
                    <PickerRow
                      key={key.id}
                      icon={<KeyIcon className={ROW_ICON} />}
                      label={key.name}
                      sub="API key"
                      selected={isPicked("api-key", key.id)}
                      onClick={() => pick("api-key", key.id)}
                    />
                  ))}
                {tab === "api-key" && apiKeys.length === 0 && (
                  <p className="px-2 py-3 text-xs text-text-muted">
                    No API keys yet.
                  </p>
                )}
              </div>
            </div>
          );
        }}
      </PickerBox>
    </div>
  );
}

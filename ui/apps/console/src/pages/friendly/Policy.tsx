import { ShieldCheckIcon } from "@heroicons/react/24/outline";
import { useNavigate, useParams } from "react-router-dom";
import type { AccessPolicy } from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import Breadcrumb from "@/components/common/Breadcrumb";
import FormRootError from "@/components/common/fields/FormRootError";
import InputField from "@/components/common/fields/InputField";
import SourceIpInput from "@/components/common/fields/SourceIpInput";
import PageLoader from "@/components/common/PageLoader";
import ResourceNotFound from "@/components/common/ResourceNotFound";
import RestrictedAction from "@/components/common/RestrictedAction";
import Choices from "@/components/friendly/Choices";
import PolicySentence from "@/components/friendly/PolicySentence";
import {
  policyConditions,
  policyWords,
  type PolicyDraft,
} from "@/components/friendly/policyWords";
import Question from "@/components/friendly/Question";
import { useAccessPolicies } from "@/hooks/useAccessPolicyRequests";
import LoginsInput from "@/pages/access-policies/LoginsInput";
import { POLICY_SUBJECT_ROLES } from "@/pages/access-policies/subjectCount";
import {
  MAX_POLICY_TAGS,
  REAUTH_PERIODS,
  usePolicyForm,
} from "@/pages/access-policies/usePolicyForm";
import { NAME_MAX_LENGTH } from "@/utils/validation";

const LIST = "/access-policies";

function membersInRole(count: number): string {
  return count === 1 ? "1 member" : `${count} members`;
}

function PolicyForm({
  editPolicy,
  others,
}: {
  editPolicy: AccessPolicy | null;
  others: AccessPolicy[];
}) {
  const navigate = useNavigate();
  const leave = () => void navigate(LIST);
  const form = usePolicyForm({ open: true, editPolicy, onSaved: leave });
  const names = {
    memberEmail: (id: string) => form.members.find((m) => m.id === id)?.email,
    apiKeyName: (id: string) => form.apiKeys.find((k) => k.id === id)?.name,
  };
  const draft: PolicyDraft = {
    subject: form.subject,
    action: form.action,
    filter: {
      all: form.filterOption === "all",
      tags: form.selectedTags.map((name) => ({ name })),
    },
    logins: form.logins,
    source_ip: form.sourceIP,
    require_reauth: form.reauthApplies && form.requireReauth,
    reauth_period: form.reauthPeriod,
  };
  const denies = form.action === "deny";
  const tagNames = [...new Set([...form.selectedTags, ...form.allTags])];
  const tagsFull = form.selectedTags.length >= MAX_POLICY_TAGS;

  return (
    <div className="pb-8">
      <Breadcrumb
        items={[
          { label: "Access Policies", to: LIST },
          { label: editPolicy?.name ?? "New policy" },
        ]}
      />
      <h1 className="text-3xl font-semibold text-text-primary sm:text-4xl">
        {editPolicy ? "Edit policy" : "New policy"}
      </h1>

      <div className="sticky -top-8 z-raised -mx-3 mt-4 bg-surface px-3 pb-3 pt-3">
        <div className="flex items-start gap-3 rounded-xl bg-card p-5">
          <span
            className="friendly-dot mt-2"
            data-state={denies ? "bad" : "on"}
          />
          <div className="min-w-0" aria-live="polite">
            <p className="break-words text-xl leading-snug text-text-primary">
              <PolicySentence words={policyWords(draft, names)} />
            </p>
            {policyConditions(draft).map((condition) => (
              <p key={condition} className="text-text-secondary">
                {condition}
              </p>
            ))}
            {form.isBroad && (
              <p className="text-text-secondary">
                This is the broadest access a policy can give.
              </p>
            )}
          </div>
        </div>
      </div>

      <div className="mt-6 grid gap-10 lg:grid-cols-[minmax(0,1fr)_18rem]">
        <form
          onSubmit={(event) => void form.handleSubmit(event)}
          className="grid gap-9"
        >
          <Question title="Allow or block?">
            <Choices
              choices={[
                { value: "allow", label: "Allow" },
                { value: "deny", label: "Block" },
              ]}
              isPicked={(value) => form.action === value}
              onPick={(value) => form.setAction(value)}
            />
            {denies && (
              <p className="mt-2 text-sm text-text-secondary">
                A block wins over every policy that allows.
              </p>
            )}
          </Question>

          <Question title="Who?">
            <Choices
              choices={[
                { value: "all-members", label: "Everyone" },
                { value: "role", label: "A role" },
                { value: "user", label: "A member" },
                { value: "api-key", label: "An API key" },
              ]}
              isPicked={(value) => form.subjectType === value}
              onPick={(value) => form.setSubjectType(value)}
            />
            {form.subjectType !== "all-members" && (
              <div className="mt-3 rounded-xl bg-card p-4">
                {form.subjectType === "role" && (
                  <Choices
                    choices={POLICY_SUBJECT_ROLES.map((role) => ({
                      value: role,
                      label: role,
                      detail: membersInRole(form.roleSubjectCount(role)),
                    }))}
                    isPicked={(role) => form.roleValue === role}
                    onPick={form.setRoleValue}
                  />
                )}
                {form.subjectType === "user" && (
                  <Choices
                    choices={form.members.map((member) => ({
                      value: member.id,
                      label: member.email,
                    }))}
                    isPicked={(id) => form.userValue === id}
                    onPick={form.setUserValue}
                  />
                )}
                {form.subjectType === "api-key" &&
                  (form.apiKeys.length > 0 ? (
                    <Choices
                      choices={form.apiKeys.map((key) => ({
                        value: key.id,
                        label: key.name,
                      }))}
                      isPicked={(id) => form.apiKeyValue === id}
                      onPick={form.setApiKeyValue}
                    />
                  ) : (
                    <p className="text-text-secondary">
                      There are no API keys in this namespace.
                    </p>
                  ))}
              </div>
            )}
          </Question>

          <Question title="On which devices?">
            <Choices
              choices={[
                { value: "all", label: "Every device" },
                { value: "tags", label: "The ones with a tag" },
              ]}
              isPicked={(value) => form.filterOption === value}
              onPick={(value) => form.setFilterOption(value)}
            />
            {form.filterOption === "tags" && (
              <div className="mt-3 rounded-xl bg-card p-4">
                {tagNames.length > 0 ? (
                  <>
                    <Choices
                      choices={tagNames.map((tag) => ({
                        value: tag,
                        label: tag,
                        disabled: tagsFull && !form.selectedTags.includes(tag),
                      }))}
                      isPicked={(tag) => form.selectedTags.includes(tag)}
                      onPick={(tag) =>
                        form.setSelectedTags((tags) =>
                          tags.includes(tag)
                            ? tags.filter((other) => other !== tag)
                            : [...tags, tag],
                        )
                      }
                    />
                    <p className="mt-3 text-sm text-text-secondary">
                      Up to {MAX_POLICY_TAGS} tags. A device needs only one of
                      them.
                    </p>
                  </>
                ) : (
                  <p className="text-text-secondary">
                    There are no tags in this namespace. Tag a device first.
                  </p>
                )}
              </div>
            )}
          </Question>

          <Question
            title="As which users?"
            hint="The logins on the device, such as root or deploy."
          >
            <LoginsInput values={form.logins} onChange={form.setLogins} />
          </Question>

          <Question title="From where?">
            <SourceIpInput
              key={form.sourceIpKey}
              id="policy-source-ip"
              label="Source IP"
              hint="Leave it empty to accept any address."
              values={form.sourceIP}
              onChange={form.setSourceIP}
              onDraftError={form.setSourceIpDraftError}
            />
          </Question>

          {form.reauthApplies && (
            <Question
              title="Confirm who they are?"
              hint="Asks the person to sign in again before the login goes through, even with a known key."
            >
              <Choices<number | "never" | null>
                choices={[{ value: "never", label: "No" }, ...REAUTH_PERIODS]}
                isPicked={(period) =>
                  form.requireReauth
                    ? form.reauthPeriod === period
                    : period === "never"
                }
                onPick={(period) => {
                  form.setRequireReauth(period !== "never");
                  form.setReauthPeriod(
                    typeof period === "number" ? period : null,
                  );
                }}
              />
            </Question>
          )}

          <Question title="What do you call it?">
            <InputField
              id="policy-name"
              label="Name"
              hideLabel
              value={form.name}
              onChange={form.setName}
              maxLength={NAME_MAX_LENGTH}
              placeholder="e.g. Operators to prod"
            />
          </Question>

          <div>
            <FormRootError message={form.error} />
            <div className="mt-2 flex flex-wrap gap-2">
              <RestrictedAction permission="AccessPolicyManage">
                <button
                  type="submit"
                  className="friendly-button"
                  data-tone="go"
                  disabled={form.confirmDisabled || form.submitting}
                >
                  {form.submitting
                    ? "Saving…"
                    : editPolicy
                      ? "Save changes"
                      : "Create policy"}
                </button>
              </RestrictedAction>
              <button type="button" className="friendly-button" onClick={leave}>
                Cancel
              </button>
            </div>
          </div>
        </form>

        {others.length > 0 && (
          <aside aria-labelledby="other-policies">
            <h2
              id="other-policies"
              className="text-xl font-semibold text-text-primary"
            >
              Already in place
            </h2>
            <ul className="friendly-rows mt-2">
              {others.map((policy) => (
                <li key={policy.id} className="py-3 text-sm">
                  <p className="text-text-muted">{policy.name}</p>
                  <p className="break-words text-text-primary">
                    <PolicySentence words={policyWords(policy, names)} />
                  </p>
                </li>
              ))}
            </ul>
          </aside>
        )}
      </div>
    </div>
  );
}

/**
 * The page that creates an access policy, or edits the one the URL names. The policy is told as a
 * sentence that follows every choice and stays in view, beside the policies already in place.
 */
export default function Policy() {
  const { id } = useParams<{ id: string }>();
  const { policies, isLoading, error } = useAccessPolicies();
  const editPolicy = policies.find((policy) => policy.id === id) ?? null;

  if (isLoading) return <PageLoader label="Loading policy" />;
  if (error) return <ApiErrorCallout error={error} />;
  if (id && !editPolicy)
    return (
      <ResourceNotFound
        icon={ShieldCheckIcon}
        resource="Policy"
        backTo={LIST}
      />
    );

  return (
    <PolicyForm
      key={id ?? "new"}
      editPolicy={editPolicy}
      others={policies.filter((policy) => policy.id !== id)}
    />
  );
}

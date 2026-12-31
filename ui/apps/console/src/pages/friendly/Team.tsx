import { PlusIcon, UserGroupIcon } from "@heroicons/react/24/outline";
import { SparklesIcon } from "@heroicons/react/24/solid";
import { useId, useState } from "react";
import { useSearchParams } from "react-router-dom";
import PageHeader from "@/components/common/PageHeader";
import RestrictedAction from "@/components/common/RestrictedAction";
import SegmentedTabs from "@/components/common/SegmentedTabs";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { useTeam } from "@/pages/team/useTeam";
import { useAuthStore } from "@/stores/authStore";
import AddAgentDialog from "./AddAgentDialog";
import AiAgents from "./AiAgents";
import ApiKeys from "./ApiKeys";
import InviteDialog from "./InviteDialog";
import NewKeyDialog from "./NewKeyDialog";
import People from "./People";

const TABS = ["people", "ai-agents", "api-keys"] as const;
type Tab = (typeof TABS)[number];

/**
 * The page at /team in the friendly interface: the people of the namespace with what each can do,
 * the AI agents, and the API keys, which programs use. The URL names the tab. Someone alone in the
 * namespace is asked to invite others in place of the button on top.
 */
export default function Team() {
  const tenant = useAuthStore((s) => s.tenant) ?? "";
  const team = useTeam(tenant);
  const { namespace } = useCurrentNamespace();
  const [search, setSearch] = useSearchParams();
  const tab = TABS.find((value) => value === search.get("tab")) ?? "people";
  const setTab = (value: Tab) =>
    setSearch(value === "people" ? {} : { tab: value }, { replace: true });
  const [inviting, setInviting] = useState(false);
  const [creatingKey, setCreatingKey] = useState(false);
  const [addingAgent, setAddingAgent] = useState(false);
  const id = useId();
  const here = namespace?.name ?? "this namespace";
  const panel = (value: Tab) => ({
    tabId: `${id}-${value}-tab`,
    panelId: `${id}-${value}-panel`,
  });
  const alone =
    !team.isLoading && team.members.length + team.invitations.length <= 1;

  const invite = (
    <RestrictedAction permission="NamespaceAddMember">
      <button
        type="button"
        className="friendly-button"
        data-tone="go"
        onClick={() => setInviting(true)}
      >
        <PlusIcon className="h-5 w-5" strokeWidth={2} />
        Invite people
      </button>
    </RestrictedAction>
  );

  return (
    <div className="pb-8">
      <PageHeader
        icon={<UserGroupIcon />}
        title="Team"
        description={
          {
            people: `Manage and invite the members of ${here}.`,
            "ai-agents": `AI agents that can use ${here}.`,
            "api-keys": `Keys that let your scripts and tools use ${here}.`,
          }[tab]
        }
      >
        {tab === "people" && !alone && !team.isLoading && invite}
        {tab === "ai-agents" && (
          <RestrictedAction permission="APIKeyCreate">
            <button
              type="button"
              className="friendly-button"
              data-tone="go"
              onClick={() => setAddingAgent(true)}
            >
              <PlusIcon className="h-5 w-5" strokeWidth={2} />
              Add AI agent
            </button>
          </RestrictedAction>
        )}
        {tab === "api-keys" && (
          <RestrictedAction permission="APIKeyCreate">
            <button
              type="button"
              className="friendly-button"
              data-tone="go"
              onClick={() => setCreatingKey(true)}
            >
              <PlusIcon className="h-5 w-5" strokeWidth={2} />
              New API key
            </button>
          </RestrictedAction>
        )}
      </PageHeader>

      <div className="mb-6 w-fit">
        <SegmentedTabs
          tabs={[
            { label: "People", value: "people", panel: panel("people") },
            {
              label: "AI agents",
              icon: (
                <SparklesIcon
                  aria-hidden="true"
                  className="-ml-1 size-[1.15rem] text-primary"
                />
              ),
              value: "ai-agents",
              panel: panel("ai-agents"),
            },
            { label: "API keys", value: "api-keys", panel: panel("api-keys") },
          ]}
          value={tab}
          onChange={setTab}
          label="Team sections"
        />
      </div>

      <div
        role="tabpanel"
        id={panel(tab).panelId}
        aria-labelledby={panel(tab).tabId}
        tabIndex={0}
      >
        {tab === "people" ? (
          <>
            <People tenantId={tenant} team={team} />
            {alone && (
              <div className="friendly-tile mt-6 !flex-row flex-wrap items-center !gap-x-6 !p-6">
                <div className="min-w-0 flex-1 basis-72">
                  <h2 className="text-xl font-semibold text-text-primary">
                    It is just you here
                  </h2>
                  <p className="mt-1 text-pretty text-text-secondary">
                    Invite the people you work with. Each one gets their own
                    login, so nobody shares a password.
                  </p>
                </div>
                {invite}
              </div>
            )}
          </>
        ) : tab === "ai-agents" ? (
          <AiAgents />
        ) : (
          <ApiKeys />
        )}
      </div>

      {addingAgent && <AddAgentDialog onClose={() => setAddingAgent(false)} />}
      {creatingKey && <NewKeyDialog onClose={() => setCreatingKey(false)} />}
      {inviting && (
        <InviteDialog tenantId={tenant} onClose={() => setInviting(false)} />
      )}
    </div>
  );
}

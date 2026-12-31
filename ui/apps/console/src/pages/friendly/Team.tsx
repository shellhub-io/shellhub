import { PlusIcon, UserGroupIcon } from "@heroicons/react/24/outline";
import { useId, useState } from "react";
import PageHeader from "@/components/common/PageHeader";
import RestrictedAction from "@/components/common/RestrictedAction";
import SegmentedTabs from "@/components/common/SegmentedTabs";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { useTeam } from "@/pages/team/useTeam";
import { useAuthStore } from "@/stores/authStore";
import ApiKeys from "./ApiKeys";
import InviteDialog from "./InviteDialog";
import NewKeyDialog from "./NewKeyDialog";
import People from "./People";

type Tab = "people" | "api-keys";

/**
 * The page at /team in the friendly interface: the people of the namespace with what each can do,
 * and the API keys, which programs use. Someone alone in the namespace is asked to invite others in
 * place of the button on top.
 */
export default function Team() {
  const tenant = useAuthStore((s) => s.tenant) ?? "";
  const team = useTeam(tenant);
  const { namespace } = useCurrentNamespace();
  const [tab, setTab] = useState<Tab>("people");
  const [inviting, setInviting] = useState(false);
  const [creatingKey, setCreatingKey] = useState(false);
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
          tab === "people"
            ? `Manage and invite the members of ${here}.`
            : `Keys that let your scripts and tools use ${here}.`
        }
      >
        {tab === "people" && !alone && !team.isLoading && invite}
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
        ) : (
          <ApiKeys />
        )}
      </div>

      {creatingKey && <NewKeyDialog onClose={() => setCreatingKey(false)} />}
      {inviting && (
        <InviteDialog tenantId={tenant} onClose={() => setInviting(false)} />
      )}
    </div>
  );
}

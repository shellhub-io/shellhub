import {
  CommandLineIcon,
  FingerPrintIcon,
  ShieldCheckIcon,
  ShieldExclamationIcon,
} from "@heroicons/react/24/outline";
import { useQuery } from "@tanstack/react-query";
import { startOfToday } from "date-fns";
import { useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { paginatedQueryOptions } from "@/api/pagination";
import { getSessions, getSessionsQueryKey, type Namespace } from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import PageLoader from "@/components/common/PageLoader";
import RestrictedAction from "@/components/common/RestrictedAction";
import { identityFailure } from "@/components/friendly/identityWords";
import Section from "@/components/friendly/Section";
import SessionRow from "@/components/friendly/SessionRow";
import { features } from "@/edition";
import { useAccessPolicies } from "@/hooks/useAccessPolicyRequests";
import { isLegacyNamespace } from "@/hooks/useNamespaceLegacy";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { usePrincipalName } from "@/hooks/usePrincipalName";
import { useSSHIdentities } from "@/hooks/useSSHIdentityRequests";
import { NamespaceModelCard } from "@/pages/settings/SshSettings";
import { useAuthStore } from "@/stores/authStore";
import { propertyFilter, toBase64Json } from "@/utils/encoding";
import { sshIdentityEndOfLife } from "@/utils/sshIdentity";
import RecordingCard from "./RecordingCard";
import TalkingCloud from "./TalkingCloud";
import WelcomeTerminal from "./WelcomeTerminal";

const OPEN_SHOWN = 5;
const LATEST_SHOWN = 3;
const REFRESH_MS = 30_000;
const OPEN = toBase64Json([propertyFilter("active", "bool", true)]);

function count(many: number, one: string, more = `${one}s`): string {
  return many === 1 ? `1 ${one}` : `${many} ${more}`;
}

function useSessionPage(perPage: number, filter?: string) {
  const { data, error } = useQuery({
    ...paginatedQueryOptions(getSessions, getSessionsQueryKey, {
      query: { page: 1, per_page: perPage, ...(filter && { filter }) },
    }),
    refetchInterval: REFRESH_MS,
  });
  return { sessions: data?.data, total: data?.totalCount, error };
}

function Way({
  step,
  to,
  icon,
  title,
  what,
  state,
}: {
  step: number;
  to: string;
  icon: ReactNode;
  title: string;
  what: string;
  state?: ReactNode;
}) {
  return (
    <li className="friendly-tile">
      <div className="flex items-center gap-3 text-primary [&>svg]:size-6">
        {icon}
        <Link
          to={to}
          className="font-semibold text-text-primary after:absolute after:inset-0 after:rounded-[18px]"
        >
          {title}
        </Link>
        <span
          aria-hidden="true"
          className="ml-auto flex size-7 items-center justify-center rounded-full bg-surface text-sm font-semibold text-text-muted"
        >
          {step}
        </span>
      </div>
      <p className="text-pretty text-sm text-text-secondary">{what}</p>
      <p className="mt-auto min-h-5 text-sm font-medium text-text-primary">
        {state}
      </p>
    </li>
  );
}

function Ways() {
  const { identities, isLoading, error } = useSSHIdentities();
  const {
    policies,
    isLoading: policiesLoading,
    error: policiesError,
  } = useAccessPolicies();
  const today = useSessionPage(
    1,
    toBase64Json([
      propertyFilter("started_at", "gt", startOfToday().toISOString()),
    ]),
  );
  const dead = identities.filter((identity) =>
    identityFailure(sshIdentityEndOfLife(identity)),
  ).length;
  const wide = policies.filter(
    ({ action, filter }) => action === "allow" && filter.all,
  ).length;

  return (
    <ol className="grid gap-3 sm:grid-cols-3">
      <Way
        step={1}
        to="/ssh-identities"
        icon={<FingerPrintIcon />}
        title="Identities"
        what="Someone knocks with a key, so you know who it is."
        state={
          !isLoading &&
          !error &&
          `${count(identities.length, "key")}${dead > 0 ? `, ${dead} no longer ${dead === 1 ? "works" : "work"}` : ""}`
        }
      />
      <Way
        step={2}
        to="/access-policies"
        icon={<ShieldCheckIcon />}
        title="Policies"
        what="A policy says which devices they may enter, and as which user."
        state={
          !policiesLoading &&
          !policiesError &&
          `${count(policies.length, "policy", "policies")}${wide > 0 ? `, ${wide} for every device` : ""}`
        }
      />
      <Way
        step={3}
        to="/sessions"
        icon={<CommandLineIcon />}
        title="Sessions"
        what="They are in. You see who, when, and what they did."
        state={
          today.total !== undefined &&
          (today.total === 0 ? "None today" : `${today.total} today`)
        }
      />
    </ol>
  );
}

function NobodyGetsIn() {
  const { policies, isLoading, error } = useAccessPolicies();
  if (isLoading || error || policies.length > 0) return null;

  return (
    <div className="friendly-need mb-8">
      <ShieldExclamationIcon className="h-6 w-6 shrink-0" aria-hidden="true" />
      <p className="min-w-0 flex-1 font-semibold text-text-primary">
        Nobody can get in yet, since there are no policies
      </p>
      <Link
        to="/access-policies/new"
        className="friendly-button"
        data-tone="go"
      >
        Add a policy
      </Link>
    </div>
  );
}

function NoIdentityYet() {
  const userId = useAuthStore((s) => s.userId);
  const { identities, isLoading, error } = useSSHIdentities();
  const mine = identities.some(({ principal_id }) => principal_id === userId);
  if (isLoading || error || mine) return null;

  return (
    <div className="friendly-need mb-8">
      <FingerPrintIcon className="h-6 w-6 shrink-0" aria-hidden="true" />
      <div className="min-w-0 flex-1">
        <p className="font-semibold text-text-primary">
          You have no identity here yet
        </p>
        <p className="text-pretty text-sm text-text-secondary">
          It is the key that tells the devices who you are. Add one now, or
          approve it the first time you connect.
        </p>
      </div>
      <RestrictedAction permission="SSHIdentityAdd">
        <Link to="/ssh-identities" className="friendly-button" data-tone="go">
          Create yours
        </Link>
      </RestrictedAction>
    </div>
  );
}

function Now() {
  const principalName = usePrincipalName();
  const open = useSessionPage(OPEN_SHOWN, OPEN);
  const latest = useSessionPage(OPEN_SHOWN + LATEST_SHOWN);
  const inside = open.sessions ?? [];
  const before = (latest.sessions ?? [])
    .filter(({ uid, active }) => !active && !inside.some((s) => s.uid === uid))
    .slice(0, LATEST_SHOWN);
  const row = (session: (typeof inside)[number]) => (
    <SessionRow
      key={session.uid}
      session={session}
      principalName={principalName}
    />
  );

  return (
    <Section
      title={
        open.total
          ? `${count(open.total, "session")} open right now`
          : "Right now"
      }
      action={
        <Link to="/sessions" className="friendly-link">
          All sessions
        </Link>
      }
    >
      <ApiErrorCallout error={open.error ?? latest.error} />
      {open.sessions && inside.length === 0 && (
        <p className="text-text-secondary">Nobody is connected.</p>
      )}
      {inside.length > 0 && (
        <ul className="friendly-rows">{inside.map(row)}</ul>
      )}
      {before.length > 0 && (
        <>
          <h3 className="mt-5 text-sm font-semibold text-text-muted">
            Before that
          </h3>
          <ul className="friendly-rows">{before.map(row)}</ul>
        </>
      )}
    </Section>
  );
}

function Hero({ ns }: { ns: Namespace }) {
  const [said, setSaid] = useState<{ id: number; words: string }>();

  return (
    <div className="friendly-access-hero mb-10 grid items-center gap-8 p-6 sm:p-9 lg:grid-cols-[minmax(0,5fr)_minmax(0,6fr)]">
      <div>
        <TalkingCloud key={said?.id} words={said?.words} />
        <h1 className="mt-4 text-balance text-3xl font-semibold leading-tight text-text-primary sm:text-4xl">
          Reach any device, from anywhere
        </h1>
        <p className="mt-2.5 text-pretty text-lg text-text-secondary">
          Open a terminal here or use the one you already have. Your devices
          need no open port and no VPN, and you decide who gets in.
        </p>
        <Link
          to="/devices"
          className="friendly-button friendly-glow mt-6"
          data-tone="go"
        >
          Pick a device
        </Link>
      </div>
      <WelcomeTerminal
        ns={ns}
        onSay={(words) => setSaid({ id: (said?.id ?? 0) + 1, words })}
      />
    </div>
  );
}

/**
 * The page at /remote-access in the friendly interface, which tells what remote access is with the
 * namespace's own state: the message people get on connecting, the three steps that let someone in,
 * who is connected, and whether sessions are recorded. The classic interface keeps the message and
 * the recording in its settings. A namespace nobody can get into says so,
 * and so does one where the user has no identity. A legacy one shows how it
 * lets people in, with the upgrade, in place of the steps.
 */
export default function RemoteAccess() {
  const { namespace: ns } = useCurrentNamespace();

  if (!ns) return <PageLoader label="Loading remote access" />;

  return (
    <div className="pb-8">
      <Hero ns={ns} />

      {isLegacyNamespace(ns) ? (
        <NamespaceModelCard ns={ns} />
      ) : (
        <>
          <NobodyGetsIn />
          <NoIdentityYet />
          <Section title="How someone gets in">
            <Ways />
          </Section>
        </>
      )}

      <Now />

      {features().paid && <RecordingCard ns={ns} />}
    </div>
  );
}

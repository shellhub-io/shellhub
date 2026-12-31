import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router-dom";
import { paginatedQueryOptions } from "@/api/pagination";
import { getSessions, getSessionsQueryKey } from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import DeviceTile from "@/components/friendly/DeviceTile";
import Face from "@/components/friendly/Face";
import Section from "@/components/friendly/Section";
import SessionRow from "@/components/friendly/SessionRow";
import { useWaitingDevices } from "@/components/friendly/useWaitingDevices";
import WaitingCards from "@/components/friendly/WaitingCards";
import { fleetSentence, greeting } from "@/components/friendly/words";
import { useDevices } from "@/hooks/useDevices";
import { useFirstRunEligible } from "@/hooks/useFirstRunEligible";
import { useStats } from "@/hooks/useNamespaceRequests";
import { usePrincipalName } from "@/hooks/usePrincipalName";
import { accountDisplayName, useAuthStore } from "@/stores/authStore";
import FindDevice from "./FindDevice";
import FirstRun from "./FirstRun";

const DEVICES_SHOWN = 6;
const SESSIONS_SHOWN = 5;
const REFRESH_MS = 30_000;

function Overview() {
  const person = useAuthStore(accountDisplayName);
  const [hello] = useState(() => greeting(new Date().getHours()));
  const { stats, isLoading: statsLoading, error: statsError } = useStats();
  const waiting = useWaitingDevices();
  const principalName = usePrincipalName();
  const { devices, error: devicesError } = useDevices({
    status: "accepted",
    perPage: DEVICES_SHOWN,
    refetchInterval: REFRESH_MS,
  });
  const { data: sessionsPage, error: sessionsError } = useQuery(
    paginatedQueryOptions(getSessions, getSessionsQueryKey, {
      query: { page: 1, per_page: SESSIONS_SHOWN },
    }),
  );
  const sessions = sessionsPage?.data ?? [];

  if (statsLoading) return null;

  const accepted = stats?.registered_devices ?? 0;
  const online = stats?.online_devices ?? 0;
  const mood =
    waiting.length > 0 ? "wait" : stats && online === 0 ? "sleep" : "ok";

  return (
    <div className="pb-8">
      <div className="flex items-start gap-3.5 sm:gap-5 sm:pt-4 max-sm:[&>svg]:h-auto max-sm:[&>svg]:w-16">
        <Face mood={mood} size={76} />
        <div className="min-w-0">
          <h1 className="break-words text-3xl font-semibold leading-tight text-text-primary sm:text-4xl">
            {hello}, <bdi>{person}</bdi>
          </h1>
          {stats && (
            <p className="mt-1.5 text-lg text-text-secondary">
              {fleetSentence(accepted, online)}
            </p>
          )}
        </div>
      </div>

      <div className="mt-4 empty:hidden">
        <ApiErrorCallout error={statsError ?? devicesError ?? sessionsError} />
      </div>

      <WaitingCards waiting={waiting} />

      {accepted > 0 && <FindDevice />}

      <Section
        title="Your devices"
        action={
          accepted > 0 && (
            <span className="flex gap-5">
              <Link to="/dashboard/map" className="friendly-link">
                On the map
              </Link>
              <Link to="/devices" className="friendly-link">
                {accepted > DEVICES_SHOWN ? `See all ${accepted}` : "See all"}
              </Link>
            </span>
          )
        }
      >
        {devices.length > 0 ? (
          <ul className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {devices.map((device) => (
              <DeviceTile key={device.uid} device={device} />
            ))}
          </ul>
        ) : (
          stats &&
          accepted === 0 && (
            <Link
              to="/devices/add"
              className="friendly-button friendly-glow"
              data-tone="go"
            >
              Add your first device
            </Link>
          )
        )}
      </Section>

      {sessions.length > 0 && (
        <Section
          title="Lately"
          action={
            <Link to="/sessions" className="friendly-link">
              All sessions
            </Link>
          }
        >
          <ul className="friendly-rows">
            {sessions.map((session) => (
              <SessionRow
                key={session.uid}
                session={session}
                principalName={principalName}
              />
            ))}
          </ul>
        </Section>
      )}
    </div>
  );
}

/**
 * The page at /dashboard in the friendly interface: how the devices are doing, what waits for the
 * user, a box that finds a device by name, the devices seen last and the latest sessions. On an
 * account's first run it is the steps to add a first device instead, which stay for the rest of the
 * visit, so the device that ends the first run is seen arriving.
 */
export default function Home() {
  const eligible = useFirstRunEligible();
  const [firstRun, setFirstRun] = useState(false);

  if (eligible === true && !firstRun) setFirstRun(true);

  if (firstRun) return <FirstRun />;
  return eligible === "loading" ? null : <Overview />;
}

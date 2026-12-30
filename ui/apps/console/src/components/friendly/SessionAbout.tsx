import { Link } from "react-router-dom";
import type { Session } from "@/client";
import CopyButton from "@/components/common/CopyButton";
import type { usePrincipalName } from "@/hooks/usePrincipalName";
import { formatDateFull } from "@/utils/date";
import { sessionDeviceName } from "@/utils/session";
import Fact from "./Fact";
import Mark from "./Mark";
import Section from "./Section";
import { sessionActor } from "./sessionActor";
import { sessionOrigin } from "./sessionOrigin";
import { sessionStory } from "./sessionStory";
import TerminalRecording from "./TerminalRecording";
import { storyTime } from "./words";

/**
 * The body of a session's page in the friendly interface: what happened, step by step and
 * with each terminal's recording in its step, then what is known about the session and a link to its
 * device.
 */
export default function SessionAbout({
  session,
  principalName,
}: {
  session: Session;
  principalName: ReturnType<typeof usePrincipalName>;
}) {
  const { device, principal, client_name, intent, active, authenticated } =
    session;
  const system = device?.info?.pretty_name;

  return (
    <>
      <Section title="What happened">
        <ol className="friendly-story">
          {sessionStory(session).map(
            ({ id, state, text, code, at, terminal }) => (
              <li key={id}>
                <time
                  dateTime={at}
                  title={at && formatDateFull(at)}
                  className="friendly-story-time"
                >
                  {at && storyTime(at, session.started_at)}
                </time>
                <Mark state={state} />
                <div className="min-w-0 break-words text-text-primary">
                  <bdi>{text}</bdi>
                  {code && (
                    <>
                      {" "}
                      <code className="break-all rounded-md bg-card px-1.5 py-0.5 text-sm">
                        {code}
                      </code>
                    </>
                  )}
                  {terminal && (
                    <TerminalRecording session={session} terminal={terminal} />
                  )}
                </div>
              </li>
            ),
          )}
        </ol>
      </Section>

      <Section title="About this session">
        <dl className="friendly-rows">
          {principal && (
            <Fact label="Who">
              <bdi>{sessionActor(session, principalName)}</bdi>
            </Fact>
          )}
          {client_name && (
            <Fact label="Through">
              <bdi>{client_name}</bdi>
            </Fact>
          )}
          {intent && (
            <Fact label="It wanted to">
              <bdi>{intent}</bdi>
            </Fact>
          )}
          <Fact label="Device">
            {device?.uid ? (
              <Link to={`/devices/${device.uid}`} className="friendly-link">
                <bdi>{sessionDeviceName(session)}</bdi>
              </Link>
            ) : (
              <bdi>{sessionDeviceName(session)}</bdi>
            )}
            {system && `, ${system}`}
          </Fact>
          <Fact label="Login">
            <bdi>{session.username}</bdi>
          </Fact>
          {sessionOrigin(session) !== "ai" && (
            <Fact label="Connected with">
              {session.web ? "The web terminal" : "An SSH client"}
            </Fact>
          )}
          <Fact label="Address">
            <span className="flex items-center gap-1">
              {session.ip_address}
              <CopyButton text={session.ip_address} />
            </span>
          </Fact>
          <Fact label="Started">{formatDateFull(session.started_at)}</Fact>
          {!active && authenticated && (
            <Fact label="Ended">{formatDateFull(session.last_seen)}</Fact>
          )}
          <Fact label="ID">
            <span className="flex items-center gap-1">
              <code className="min-w-0 truncate font-mono text-sm">
                {session.uid}
              </code>
              <CopyButton text={session.uid} />
            </span>
          </Fact>
        </dl>
      </Section>
    </>
  );
}

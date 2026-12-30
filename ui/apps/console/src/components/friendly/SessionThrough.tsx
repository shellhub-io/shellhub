import type { Session } from "@/client";

/**
 * The AI client a session was opened for and what it wanted, or nothing when a person opened it.
 */
export default function SessionThrough({
  session: { client_name, intent },
}: {
  session: Session;
}) {
  if (!client_name) return null;
  return (
    <>
      Through <bdi>{client_name}</bdi>
      {intent && (
        <>
          : <bdi>{intent}</bdi>
        </>
      )}
    </>
  );
}

import { SparklesIcon } from "@heroicons/react/24/outline";
import type { AiClient } from "./aiClients";

/**
 * The logo of an AI client, decorative, or the generic AI icon for one we do not know.
 */
export default function ClientLogo({
  client,
  className,
}: {
  client?: AiClient;
  className: string;
}) {
  if (!client) return <SparklesIcon aria-hidden="true" className={className} />;
  return (
    <svg
      viewBox="0 0 24 24"
      fill="currentColor"
      color={client.color}
      className={className}
      aria-hidden="true"
    >
      <path d={client.path} />
    </svg>
  );
}

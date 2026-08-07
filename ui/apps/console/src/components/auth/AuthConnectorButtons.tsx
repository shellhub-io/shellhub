import type { ReactNode } from "react";
import { ArrowRightEndOnRectangleIcon } from "@heroicons/react/24/outline";
import {
  Button,
  GithubIcon,
  GoogleIcon,
} from "@shellhub/design-system/primitives";
import type { AuthConnector } from "@/client";

const connectorIcons: Record<string, ReactNode> = {
  google: <GoogleIcon className="w-4 h-4" />,
  github: <GithubIcon className="w-4 h-4" />,
};

interface AuthConnectorButtonsProps {
  connectors: AuthConnector[];
  variant?: "primary" | "secondary";
}

/**
 * One button per identity provider the server brokers, shared by the sign-in and sign-up pages.
 * A click navigates the whole page to the provider rather than fetching, because the browser has
 * to follow the provider's redirects.
 */
export default function AuthConnectorButtons({
  connectors,
  variant = "secondary",
}: AuthConnectorButtonsProps) {
  return (
    <>
      {connectors.map((connector) => (
        <Button
          key={connector.id}
          variant={variant}
          fullWidth
          icon={
            connectorIcons[connector.type] ?? (
              <ArrowRightEndOnRectangleIcon className="w-4 h-4" />
            )
          }
          data-testid={`sso-connector-${connector.id}`}
          onClick={() => {
            window.location.assign(
              `/api/auth/sso/${encodeURIComponent(connector.id)}`,
            );
          }}
        >
          {`Continue with ${connector.name}`}
        </Button>
      ))}
    </>
  );
}

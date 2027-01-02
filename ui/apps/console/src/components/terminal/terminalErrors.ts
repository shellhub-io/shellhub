import { sentence } from "@/components/containers/containerErrors";
import { features } from "@/edition";
import { CREDENTIALS_NOT_FOUND, type TerminalEnd } from "./terminalConnection";

interface ErrorEntry {
  title?: string;
  message: string;
  reconnect: boolean;
  hints: string[];
  links?: Array<{ label: string; to: string }>;
}

/**
 * A terminal failure as the banner shows it. reconnect says whether opening the terminal again
 * could help, which decides if the button is offered at all; reconnectLabel names that button
 * when "Retry" would not say what it does. resume offers the Resume dialog instead. hints and
 * links are the other ways out.
 */
export interface TerminalError {
  title: string;
  message: string;
  reconnect: boolean;
  reconnectLabel?: string;
  resume?: boolean;
  hints: string[];
  links: Array<{ label: string; to: string }>;
}

const errorMap: Record<string, ErrorEntry> = {
  "failed to authenticate to device": {
    message: "The username or password is incorrect.",
    reconnect: true,
    hints: [
      "The username must match the OS user on the device, not your ShellHub account.",
    ],
  },
  "failed to find the device": {
    message: "Cannot reach this device.",
    reconnect: false,
    hints: ["The device may be offline or removed from ShellHub."],
    links: [{ label: "Device details", to: "/devices/$uid" }],
  },
  "failed to connect to device": {
    message: "Cannot reach this device.",
    reconnect: false,
    hints: [
      "Make sure the device is powered on and the ShellHub agent is running.",
    ],
    links: [{ label: "Device details", to: "/devices/$uid" }],
  },
  "failed to create a session between the server to the agent": {
    message: "Connected to the device but could not start a session.",
    reconnect: false,
    hints: [
      "This is usually temporary. Wait a few seconds and try again.",
      "If it persists, the ShellHub agent on the device may need to be restarted.",
    ],
  },
  "failed to get the shell to agent": {
    message: "Connected to the device but it refused to open a shell.",
    reconnect: false,
    hints: [
      "Check that the user has a valid login shell (not /usr/sbin/nologin or /bin/false).",
      "On containerized agents, make sure a shell is available inside the container.",
    ],
  },
  "failed to request the pty to agent": {
    message: "Connected to the device but terminal allocation was denied.",
    reconnect: false,
    hints: [
      "The device may have too many open terminals. Close unused sessions and try again.",
    ],
  },
  [CREDENTIALS_NOT_FOUND]: {
    message: "Your session credentials have expired.",
    reconnect: false,
    hints: [
      "This happens when the connection takes too long to establish. Close and open a new terminal.",
    ],
  },
  "failed to get auth data from key": {
    message: "The selected public key could not be used for authentication.",
    reconnect: false,
    hints: [
      "The key may have been deleted or modified since you selected it.",
      "Verify the key is still registered in your SSH key settings.",
    ],
  },
  "failed to use the public key for this action": {
    message: "This public key is not authorized for this device.",
    reconnect: false,
    hints: [
      "Public keys must be associated with the target device or its tags.",
    ],
  },
  "connections using public keys are not permitted when the agent version is 0.5.x or earlier":
    {
      message: "This device does not support public key authentication.",
      reconnect: true,
      hints: [
        "The ShellHub agent is v0.5.x or earlier. Update to v0.6.0+ for public key support, or reconnect using a password.",
      ],
      links: [{ label: "Device details", to: "/devices/$uid" }],
    },
  "access to the device has been denied": {
    title: "Access denied",
    message: "You do not have permission to access this device.",
    reconnect: false,
    hints: ["Access may be restricted by a billing limit or namespace policy."],
  },
};

const HTTP_CONNECT_ERROR: TerminalError = {
  title: "Connection failed",
  message: "Could not start the session.",
  reconnect: true,
  hints: [
    "The ShellHub server may be temporarily unavailable. Try again in a moment.",
  ],
  links: [],
};

const ACCESS_DENIED_ERROR: TerminalError = {
  title: "Your role cannot connect",
  message: "Your role does not allow connecting to devices.",
  reconnect: false,
  hints: ["Ask a namespace administrator for a role with device access."],
  links: [],
};

const WS_CLOSE_ERROR: TerminalError = {
  title: "Disconnected",
  message: "The session has ended.",
  reconnect: false,
  hints: [],
  links: [],
};

const WS_NETWORK_ERROR: TerminalError = {
  title: "Connection error",
  message: "Could not reach the device.",
  reconnect: false,
  hints: [
    "Check your network connection and make sure the ShellHub server is running.",
  ],
  links: [],
};

const TERMINAL_REPLACED_ERROR: TerminalError = {
  title: "Opened elsewhere",
  message: "This terminal was opened in another tab or window.",
  reconnect: true,
  hints: [],
  links: [],
};

const ENDED_ERROR: TerminalError = {
  title: "Shell ended",
  message: "The server no longer keeps this terminal.",
  reconnect: true,
  reconnectLabel: "New terminal",
  hints: [
    "It was closed from another browser, its shell exited, or it stayed detached for 24 hours.",
  ],
  links: [],
};

const LIMIT_ERROR: TerminalError = {
  title: "Too many terminals",
  message: "Your account keeps as many terminals open as it can.",
  reconnect: false,
  resume: true,
  hints: ["End one of them in the Resume dialog to open another."],
  links: [],
};

/**
 * The device asked for a fresh re-authentication and the user dismissed it. Retrying is
 * offered, since it will prompt again.
 */
export const WS_REAUTH_CANCELLED: TerminalError = {
  title: "Re-authentication needed",
  message: "This device requires a fresh re-authentication to connect.",
  reconnect: true,
  hints: [],
  links: [],
};

const UNREGISTERED_ERROR: TerminalError = {
  title: "Browser not registered",
  message: "Opening a container needs this browser's SSH key.",
  reconnect: true,
  hints: [],
  links: [],
};

const STOPPED_ERROR: TerminalError = {
  title: "Log ended",
  message: "The container stopped.",
  reconnect: true,
  reconnectLabel: "Follow again",
  hints: [],
  links: [],
};

const INTERRUPTED_ERROR: TerminalError = {
  title: "Log interrupted",
  message: "The connection to the container's log was lost.",
  reconnect: true,
  reconnectLabel: "Follow again",
  hints: [],
  links: [],
};

const APPROVAL_REFUSED_PREFIX = "the login approval was refused: ";
const CONTAINER_REFUSED_PREFIX = "the container's terminal was refused: ";
const TERMINAL_NOT_FOUND = "failed to find the terminal";
const TERMINAL_REPLACED = "the terminal was opened somewhere else";
const TERMINAL_LIMIT = "the account keeps as many terminals as it can";

const containerError = (message: string): TerminalError => ({
  title: "Could not open the container",
  message,
  reconnect: true,
  hints: [],
  links: [],
});

/**
 * Turns a server error string into the banner's contents. A new namespace changes the advice —
 * the same failure has a different remedy when access is granted by identity rather than by
 * key — so it is a parameter rather than read here.
 */
export function resolveError(
  raw: string,
  deviceUid: string,
  isNewNamespace: boolean,
): TerminalError {
  if (raw.startsWith(APPROVAL_REFUSED_PREFIX)) {
    return {
      title: "Login not approved",
      message: raw.slice(APPROVAL_REFUSED_PREFIX.length).trim(),
      reconnect: true,
      hints: [],
      links: [],
    };
  }

  if (raw.startsWith(CONTAINER_REFUSED_PREFIX))
    return containerError(
      sentence(
        raw.slice(CONTAINER_REFUSED_PREFIX.length).trim() ||
          "the container could not be opened",
      ),
    );

  if (raw === TERMINAL_NOT_FOUND) return WS_CLOSE_ERROR;
  if (raw === TERMINAL_REPLACED) return TERMINAL_REPLACED_ERROR;
  if (raw === TERMINAL_LIMIT) return LIMIT_ERROR;

  const entry = errorMap[raw];
  if (!entry) {
    return {
      title: "Connection failed",
      message: "An unexpected error occurred.",
      reconnect: false,
      hints: [],
      links: [],
    };
  }

  const hints = entry.hints.map((h) =>
    isNewNamespace ? h.replace("namespace policy", "access policy") : h,
  );

  const links = (entry.links ?? []).map((l) => ({
    ...l,
    to: l.to.replace("$uid", encodeURIComponent(deviceUid)),
  }));

  if (features().paid) {
    hints.push(
      isNewNamespace
        ? "An access policy may be blocking this connection."
        : "A firewall rule may be blocking this connection.",
    );
    links.push({
      label: isNewNamespace ? "Access policies" : "Firewall rules",
      to: isNewNamespace ? "/access-policies" : "/firewall-rules",
    });
  }

  return {
    title: entry.title ?? "Connection failed",
    message: entry.message,
    reconnect: entry.reconnect,
    hints,
    links,
  };
}

/**
 * The banner for a terminal that ended. Only a server error is read through resolveError, so
 * deviceUid and isNewNamespace matter only for one.
 */
export function endError(
  end: TerminalEnd,
  deviceUid: string,
  isNewNamespace: boolean,
): TerminalError {
  switch (end.reason) {
    case "server":
      return resolveError(end.message, deviceUid, isNewNamespace);
    case "container":
      return containerError(end.message);
    case "stopped":
      return STOPPED_ERROR;
    case "interrupted":
      return INTERRUPTED_ERROR;
    case "unregistered":
      return UNREGISTERED_ERROR;
    case "accessDenied":
      return ACCESS_DENIED_ERROR;
    case "limit":
      return LIMIT_ERROR;
    case "startFailed":
      return HTTP_CONNECT_ERROR;
    case "closed":
      return WS_CLOSE_ERROR;
    case "network":
      return WS_NETWORK_ERROR;
    case "ended":
      return ENDED_ERROR;
  }
}

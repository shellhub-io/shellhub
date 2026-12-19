import { useEffect, useRef, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import {
  confirmSshApprovalMutation,
  getSshApproval,
  rejectSshApprovalMutation,
} from "@/client";
import { isSdkError } from "@/api/errors";
import {
  isIdentityLimitReached,
  SSH_IDENTITY_LIMIT_MESSAGE,
} from "@/utils/sshIdentity";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";

/**
 * Drives the SSH approval modal: fetch the pending request, then let the member
 * confirm or reject it. A login the gateway holds open is decided by the person
 * who started it; a connection's request for its own SSH key is allowed only by
 * the owner or an administrator of its namespace.
 *
 *  loading   → fetching the request details
 *  pending   → request is open; show details + Confirm/Reject + countdown
 *  confirmed → the approval went through (or a prior decision confirmed it)
 *  rejected  → the request was rejected
 *  expired   → the countdown elapsed, or the code is unknown/expired (404)
 *  error     → the request could not be fetched (non-404)
 */
export type ApprovalPhase =
  | "loading"
  | "pending"
  | "confirmed"
  | "rejected"
  | "expired"
  | "error";

/** What confirming does. The whole screen branches on this. */
export type ApprovalKind = "identity" | "reauth" | "api-key";

/**
 * What is being approved: on a login, which device, as whom, and from where; on a connection's key
 * request, which connection asks to enroll which key, and from where. The IP address is what a user
 * checks the request against, so it is shown rather than merely logged.
 */
export interface ApprovalDetails {
  sshid: string;
  deviceName: string;
  username: string;
  ipAddress: string;
  requestedAt: string;
  fingerprint: string;
  code: string;
  kind: ApprovalKind;
  reauthPeriod: number;
  namespace: string;
  apiKeyName: string;
}

function decisionErrorMessage(err: unknown, kind: ApprovalKind | undefined) {
  if (isIdentityLimitReached(err)) return SSH_IDENTITY_LIMIT_MESSAGE;
  if (kind !== "api-key") return "Something went wrong. Please try again.";
  if (isSdkError(err) && err.status === 403) {
    return "Your role cannot allow this. Ask an administrator or the owner.";
  }
  if (isSdkError(err) && err.status === 409) {
    return "Another account or connection already holds this key, or this connection's copy of it expired. Ask the AI client for a new key.";
  }

  return "Something went wrong. Please try again.";
}

/** Fallback window when the server does not report one. */
const APPROVAL_TTL_SECONDS = 90;

/**
 * Drives the SSH approval screen: fetches the pending request, counts its lifetime down, and
 * carries the decision back. The request expires on the server, so the countdown reaching zero
 * moves to the expired phase rather than leaving a button that would fail.
 */
export function useSSHApproval(code: string) {
  const [phase, setPhase] = useState<ApprovalPhase>("loading");
  const [details, setDetails] = useState<ApprovalDetails | null>(null);
  const [secondsLeft, setSecondsLeft] = useState(APPROVAL_TTL_SECONDS);
  const [totalSeconds, setTotalSeconds] = useState(APPROVAL_TTL_SECONDS);
  const [deciding, setDeciding] = useState(false);
  const [actionError, setActionError] = useState("");
  const [confirmationCode, setConfirmationCode] = useState("");
  const expiresAtRef = useRef(0);
  const invalidateIdentities = useInvalidateByIds(
    "listSshIdentities",
    "listApiKeySshIdentities",
  );
  const confirmMutation = useMutation({
    ...confirmSshApprovalMutation(),
    onSuccess: invalidateIdentities,
  });
  const rejectMutation = useMutation(rejectSshApprovalMutation());

  useEffect(() => {
    let cancelled = false;

    void (async () => {
      if (!code) {
        setPhase("expired");
        return;
      }

      setPhase("loading");
      try {
        const { data } = await getSshApproval({
          path: { code },
          throwOnError: true,
        });
        if (cancelled) return;

        setDetails({
          sshid: data.sshid ?? "",
          deviceName: data.device_name ?? "",
          username: data.username ?? "",
          ipAddress: data.ip_address ?? "",
          requestedAt: data.requested_at ?? "",
          fingerprint: data.fingerprint ?? "",
          code: data.code ?? code,
          kind: data.kind ?? "identity",
          reauthPeriod: data.reauth_period ?? 0,
          namespace: data.namespace ?? "",
          apiKeyName: data.api_key_name ?? "",
        });

        if (data.state === "confirmed") {
          setPhase("confirmed");
          return;
        }
        if (data.state === "rejected") {
          setPhase("rejected");
          return;
        }

        const left = data.expires_in_seconds ?? APPROVAL_TTL_SECONDS;
        expiresAtRef.current = Date.now() + left * 1000;
        setSecondsLeft(left);
        setTotalSeconds(left);
        setPhase("pending");
      } catch (err) {
        if (cancelled) return;
        setPhase(isSdkError(err) && err.status === 404 ? "expired" : "error");
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [code]);

  useEffect(() => {
    if (phase !== "pending") return undefined;

    const tick = () => {
      const left = Math.max(
        0,
        Math.ceil((expiresAtRef.current - Date.now()) / 1000),
      );
      setSecondsLeft(left);
      if (left <= 0) setPhase("expired");
    };

    tick();
    const id = window.setInterval(tick, 1000);
    return () => window.clearInterval(id);
  }, [phase]);

  const decide = async (
    decision: "confirm" | "reject",
  ): Promise<string | null> => {
    if (!code || deciding) return null;
    setDeciding(true);
    setActionError("");
    try {
      let confirmed = "";
      if (decision === "confirm") {
        const result = await confirmMutation.mutateAsync({ path: { code } });
        confirmed = result?.confirmation_code ?? "";
      } else {
        await rejectMutation.mutateAsync({ path: { code } });
      }
      setConfirmationCode(confirmed);
      setPhase(decision === "confirm" ? "confirmed" : "rejected");

      return confirmed;
    } catch (err) {
      if (isSdkError(err) && err.status === 404) {
        setPhase("expired");
        return null;
      }
      setActionError(decisionErrorMessage(err, details?.kind));

      return null;
    } finally {
      setDeciding(false);
    }
  };

  const confirm = () => decide("confirm");
  const reject = () => decide("reject");

  return {
    phase,
    details,
    secondsLeft,
    totalSeconds,
    confirm,
    reject,
    confirmationCode,
    setConfirmationCode,
    markConfirmed: () => setPhase("confirmed"),
    deciding,
    actionError,
  };
}

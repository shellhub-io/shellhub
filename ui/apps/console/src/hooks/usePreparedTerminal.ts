import { useEffect, useRef } from "react";
import {
  prepareTerminal,
  type PreparedTerminal,
} from "@/components/terminal/preparedTerminal";
import { ensureBrowserKey } from "@/utils/browserKey";
import { DEFAULT_LOGIN } from "@/utils/sshid";

const TYPING_SETTLE_MS = 400;

/**
 * Keeps a terminal to the device prepared as username while enabled, with the key this browser
 * holds for scope, which must be enrolled already. A new username, device or scope discards it and
 * prepares another once the typing settles, and so does unmounting, without another. The function
 * returned hands the prepared terminal over, or undefined when there is none yet; from then on the
 * caller owns it.
 */
export function usePreparedTerminal({
  enabled,
  deviceUid,
  username,
  scope,
}: {
  enabled: boolean;
  deviceUid: string;
  username: string;
  scope: string | null;
}): () => PreparedTerminal | undefined {
  const prepared = useRef<PreparedTerminal>(undefined);

  useEffect(() => {
    if (!enabled || !scope) return;
    let stopped = false;

    const timer = setTimeout(
      () => {
        void ensureBrowserKey(scope).then((key) => {
          if (stopped || !key) return;
          prepared.current = prepareTerminal({ deviceUid, username, key });
        });
      },
      username === DEFAULT_LOGIN ? 0 : TYPING_SETTLE_MS,
    );

    return () => {
      stopped = true;
      clearTimeout(timer);
      prepared.current?.discard();
      prepared.current = undefined;
    };
  }, [enabled, deviceUid, username, scope]);

  return () => {
    const taken = prepared.current;
    prepared.current = undefined;
    return taken;
  };
}

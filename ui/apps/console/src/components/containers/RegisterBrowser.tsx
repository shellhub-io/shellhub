import { FingerPrintIcon } from "@heroicons/react/24/outline";
import { Button, Callout } from "@shellhub/design-system/primitives";
import { useQuery } from "@tanstack/react-query";
import Modal from "@/components/common/Modal";
import BrowserEnrollDialog from "@/components/terminal/BrowserEnrollDialog";
import { NO_BROWSER_KEY, useEnrollBrowserKey } from "@/hooks/useBrowserKey";
import { useAuthStore } from "@/stores/authStore";
import {
  browserKeyScope,
  browserLabel,
  ensureBrowserKey,
} from "@/utils/browserKey";

/**
 * Asks to register this browser's SSH key, which the server wants before it opens a container, or says
 * that the browser cannot hold one. onClose fires when it is over, with whether the browser is registered.
 */
export default function RegisterBrowser({
  onClose,
}: {
  onClose: (registered: boolean) => void;
}) {
  const giveUp = () => onClose(false);
  const scope = useAuthStore((s) =>
    browserKeyScope(s.userId ?? "", s.tenant ?? ""),
  );
  const enroll = useEnrollBrowserKey();
  const { data: key, isPending } = useQuery({
    queryKey: ["container-browser-key", scope],
    queryFn: () => ensureBrowserKey(scope),
    gcTime: 0,
  });

  if (isPending) return null;

  if (!key)
    return (
      <Modal
        open
        onClose={giveUp}
        icon={<FingerPrintIcon />}
        title="This browser cannot be registered"
        description="Opening a container from here needs an SSH key kept in the browser."
        footer={
          <Button variant="ghost" onClick={giveUp}>
            Close
          </Button>
        }
      >
        <Callout variant="error">
          {NO_BROWSER_KEY} The docker CLI still works.
        </Callout>
      </Modal>
    );

  return (
    <BrowserEnrollDialog
      open
      defaultName={browserLabel()}
      confirmLabel="Register browser"
      onClose={giveUp}
      onConfirm={async (name) => {
        await enroll(scope, key, name);
        onClose(true);
      }}
    />
  );
}

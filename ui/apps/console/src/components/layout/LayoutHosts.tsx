import { useEffect } from "react";
import { useLocation } from "react-router-dom";
import CommandPalette from "@/components/commandPalette/CommandPalette";
import ResumeTerminalsDialog from "@/components/commandPalette/ResumeTerminalsDialog";
import VaultAutoLockBanner from "@/components/vault/VaultAutoLockBanner";
import { useSyncWorkspaceTab } from "@/hooks/useSyncWorkspaceTab";
import { useTerminalThemeStore } from "@/stores/terminalThemeStore";
import { isAdminPath } from "@/utils/adminRoute";
import DeviceChooserTrigger from "../billing/DeviceChooserTrigger";
import CreateNamespaceHost from "./CreateNamespaceHost";

/**
 * What every signed-in shell needs whatever it looks like: the dialogs any page can open, the
 * saved terminal theme, and the context tabs kept in step with the current path.
 */
export default function LayoutHosts() {
  const { pathname } = useLocation();
  const restoreTerminalTheme = useTerminalThemeStore((s) => s.restoreTheme);
  useEffect(() => {
    void restoreTerminalTheme();
  }, [restoreTerminalTheme]);
  useSyncWorkspaceTab(pathname, isAdminPath(pathname));

  return (
    <>
      <CommandPalette />
      <ResumeTerminalsDialog />
      <CreateNamespaceHost />
      <DeviceChooserTrigger />
      <VaultAutoLockBanner />
    </>
  );
}

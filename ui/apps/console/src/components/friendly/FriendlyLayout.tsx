import { ArrowLeftIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { useState } from "react";
import { Link, Outlet, useLocation } from "react-router-dom";
import ScrollFades from "@/components/common/ScrollFades";
import AdminNavBar, { belowAdminNavBar } from "@/components/layout/AdminNavBar";
import ChatwootProvider from "@/components/layout/ChatwootProvider";
import LayoutBanners from "@/components/layout/LayoutBanners";
import LayoutHosts from "@/components/layout/LayoutHosts";
import { SidebarMobileDrawer } from "@/components/layout/SidebarShell";
import SkipToContentLink from "@/components/layout/SkipToContentLink";
import WindowControls from "@/components/layout/WindowControls";
import TerminalManager from "@/components/terminal/TerminalManager";
import { useIsDesktop } from "@/hooks/useIsDesktop";
import { useNamespaces } from "@/hooks/useNamespaceRequests";
import { useScrollEdges } from "@/hooks/useScrollEdges";
import { useAuthStore } from "@/stores/authStore";
import { isAdminPath } from "@/utils/adminRoute";
import { desktopWindow } from "@/utils/desktopWindow";
import FriendlySide from "./FriendlySide";
import FriendlyTabs from "./FriendlyTabs";
import WindowHead from "./WindowHead";

/**
 * The shell of the friendly interface: a sidebar on the sky and one white sheet holding the page.
 * A terminal opens over the page inside the sheet and leaves the sidebar in place, where it stays
 * listed until closed. On a narrow window the sidebar becomes a drawer behind a bottom bar. The
 * page remounts when the path or the active namespace changes, as in AppLayout. For a user with no
 * namespace yet, who can only reach their account and preferences, there is nothing to navigate: the
 * sheet takes the whole window and starts with the way back to getting one.
 */
export default function FriendlyLayout() {
  const { pathname } = useLocation();
  const tenant = useAuthStore((s) => s.tenant);
  const isDesktop = useIsDesktop();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const {
    ref: scrollRef,
    moreAbove,
    moreBelow,
  } = useScrollEdges<HTMLElement>();
  const { namespaces, isLoading } = useNamespaces();
  const isAdminRoute = isAdminPath(pathname);
  const alone = !isLoading && namespaces.length === 0 && !isAdminRoute;

  return (
    <ChatwootProvider>
      <div className="flex h-dvh flex-col overflow-hidden">
        <SkipToContentLink />
        <LayoutBanners />
        {desktopWindow() && (
          <div
            data-tauri-drag-region
            className="flex shrink-0 justify-end px-2 pt-1"
          >
            <WindowControls />
          </div>
        )}
        <div className="flex min-h-0 flex-1">
          {isDesktop && !alone && (
            <aside className="w-[15.5rem] shrink-0">
              <FriendlySide />
            </aside>
          )}
          <div
            className={cn(
              "flex min-w-0 flex-1 flex-col",
              alone ? "p-2.5" : isDesktop ? "py-2.5 pr-2.5" : "px-2 pt-2",
            )}
          >
            <div className="friendly-sheet flex min-h-0 flex-1 flex-col overflow-hidden bg-surface">
              <WindowHead />
              <div className="relative min-h-0 flex-1">
                {isAdminRoute && <AdminNavBar compact={!isDesktop} />}
                <main
                  id="main-content"
                  ref={scrollRef}
                  tabIndex={-1}
                  key={`${tenant}:${pathname}`}
                  className={cn(
                    "friendly-page absolute inset-0 overflow-y-auto p-8 pb-4 outline-none",
                    isAdminRoute && belowAdminNavBar,
                  )}
                >
                  {alone && (
                    <div className="-mb-2">
                      <Link
                        to="/dashboard"
                        className="-ml-1 inline-flex items-center gap-1.5 rounded-lg p-1 font-medium text-text-secondary hover:text-text-primary"
                      >
                        <ArrowLeftIcon className="h-4 w-4" strokeWidth={2} />
                        Get started
                      </Link>
                    </div>
                  )}
                  <Outlet />
                </main>
                <ScrollFades moreAbove={moreAbove} moreBelow={moreBelow} />
                <TerminalManager />
              </div>
            </div>
            {!isDesktop && !alone && (
              <FriendlyTabs onMore={() => setDrawerOpen(true)} />
            )}
          </div>
        </div>
        {!isDesktop && (
          <SidebarMobileDrawer
            open={drawerOpen}
            onClose={() => setDrawerOpen(false)}
          >
            <div className="h-full bg-background">
              <FriendlySide onNavigate={() => setDrawerOpen(false)} />
            </div>
          </SidebarMobileDrawer>
        )}
        <LayoutHosts />
      </div>
    </ChatwootProvider>
  );
}

import { cn } from "@shellhub/design-system/cn";
import { ShellHubLogo } from "@shellhub/design-system/primitives";
import { Outlet, useLocation } from "react-router-dom";
import AuthFooterLinks from "@/components/common/AuthFooterLinks";
import QuietScreen from "@/components/friendly/QuietScreen";
import SignInShowcase from "@/components/friendly/SignInShowcase";
import {
  columnWidths,
  type ColumnWidth,
} from "@/components/layout/columnWidths";
import { features } from "@/edition";
import { useFriendly } from "@/stores/interfaceStore";

const SHOWCASED = new Set(["/login", "/sign-up"]);

interface AuthLayoutProps {
  width?: ColumnWidth;
}

/**
 * The shell of the screens outside the console: the logo and a card holding the screen. The
 * community edition gets the docs, version and community line under it; the paid editions end
 * at the card. The column is the form's width unless a screen asks for the wide one. The friendly
 * interface shows a QuietScreen instead, with the showcase beside signing in and signing up.
 */
export default function AuthLayout({ width = "md" }: AuthLayoutProps) {
  const friendly = useFriendly();
  const { pathname } = useLocation();

  if (friendly)
    return (
      <QuietScreen
        card
        showcase={SHOWCASED.has(pathname) && <SignInShowcase />}
        width={width}
        footer={!features().paid && <AuthFooterLinks />}
      >
        <Outlet />
      </QuietScreen>
    );

  return (
    <div className="relative min-h-screen bg-background grid-bg">
      <main
        className={cn(
          "relative w-full mx-auto px-4 sm:px-6 pt-16 pb-16 flex flex-col",
          columnWidths[width],
        )}
      >
        <ShellHubLogo className="h-10 mb-10" />
        <div
          data-testid="auth-card"
          className="bg-surface border border-border rounded-2xl p-8"
        >
          <Outlet />
        </div>
        {!features().paid && <AuthFooterLinks />}
      </main>
    </div>
  );
}

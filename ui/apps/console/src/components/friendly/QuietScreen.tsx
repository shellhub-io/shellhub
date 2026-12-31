import { cn } from "@shellhub/design-system/cn";
import { ShellHubLogo } from "@shellhub/design-system/primitives";
import type { ReactNode } from "react";
import {
  columnWidths,
  type ColumnWidth,
} from "@/components/layout/columnWidths";
import WindowControls from "@/components/layout/WindowControls";
import Face from "./Face";

/**
 * A friendly screen outside the console, which asks for one thing: the face, the screen's own
 * heading and controls on the open page, and nothing around them but a footer. card puts the
 * ShellHub logo in place of the face and the screen in a card, for the sign-in screens, and
 * showcase fills the other half of a wider card where the window has room.
 */
export default function QuietScreen({
  width = "md",
  card = false,
  showcase,
  footer,
  children,
}: {
  width?: ColumnWidth;
  card?: boolean;
  showcase?: ReactNode;
  footer?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div
      className={cn(
        "flex h-dvh flex-col overflow-y-auto",
        !card && "friendly-quiet",
      )}
    >
      <div
        data-tauri-drag-region
        className="flex min-h-8 shrink-0 justify-end px-2 pt-1"
      >
        <WindowControls />
      </div>
      <main
        id="main-content"
        tabIndex={-1}
        className={cn(
          "m-auto w-full px-4 py-8 outline-none",
          showcase ? "max-w-md lg:max-w-4xl" : columnWidths[width],
        )}
      >
        {card ? (
          <>
            {!showcase && (
              <ShellHubLogo
                fill="currentColor"
                className="mx-auto mb-8 h-11 text-primary"
              />
            )}
            <div
              className={cn(
                "friendly-sheet overflow-hidden bg-surface",
                showcase && "grid lg:grid-cols-2",
              )}
            >
              <div className={showcase ? "p-6 sm:p-10" : "p-6 sm:p-9"}>
                {showcase && (
                  <ShellHubLogo
                    fill="currentColor"
                    className="mb-9 h-9 text-primary"
                  />
                )}
                {children}
              </div>
              {showcase && <div className="hidden lg:grid">{showcase}</div>}
            </div>
          </>
        ) : (
          <>
            <div className="mb-6 flex justify-center">
              <Face size={92} />
            </div>
            {children}
          </>
        )}
      </main>
      {footer && (
        <footer className="mx-auto w-full max-w-md shrink-0 px-4 pb-6">
          {footer}
        </footer>
      )}
    </div>
  );
}

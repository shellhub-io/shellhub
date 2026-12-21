import { XMarkIcon } from "@heroicons/react/24/outline";
import { useEffect, useRef, useState } from "react";
import { ActionButton } from "@/components";
import { useLocale } from "@/components/useLocale";
import { track } from "@/lib/analytics";
import { watchDemo } from "@/links";
import { m } from "@/paraglide/messages";
import { chapters, totalMinutes } from "./watch/chapters";

const SHOWN = "demo-exit-offer-shown";

function shownBefore(): boolean {
  try {
    return window.localStorage.getItem(SHOWN) === "1";
  } catch {
    return false;
  }
}

function rememberShown() {
  try {
    window.localStorage.setItem(SHOWN, "1");
  } catch {
    return;
  }
}

/**
 * ExitOffer is the offer /demo makes to a visitor about to leave without booking: watch the
 * recorded demo at /demo/watch instead. It opens when the pointer leaves the window through the top
 * edge, once per browser, or once per page load where the browser refuses local storage, and never
 * while disabled, as after the form was sent. Escape, the close button, Back to the form or a click
 * outside it closes it. While open it keeps Tab inside it, and on closing it hands focus back to
 * where it was. A touch screen never shows it, since it has no pointer to leave.
 */
export function ExitOffer({ disabled = false }: { disabled?: boolean }) {
  const locale = useLocale();
  const [open, setOpen] = useState(false);
  const card = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (disabled) return;
    const page = document.documentElement;
    let shown = false;
    const onLeave = (e: MouseEvent) => {
      if (e.clientY > 0 || shown || shownBefore()) return;
      shown = true;
      rememberShown();
      setOpen(true);
      track({ event: "exit_offer_shown", params: {} });
    };
    page.addEventListener("mouseleave", onLeave);
    return () => page.removeEventListener("mouseleave", onLeave);
  }, [disabled]);

  useEffect(() => {
    if (!open) return;
    const before = document.activeElement;
    const focusable = () => [
      ...(card.current?.querySelectorAll<HTMLElement>("a, button") ?? []),
    ];
    focusable()[0]?.focus();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setOpen(false);
        return;
      }
      if (e.key !== "Tab") return;
      const items = focusable();
      const first = items[0];
      const last = items[items.length - 1];
      const at = document.activeElement;
      const inside = card.current?.contains(at) ?? false;
      if (e.shiftKey && (!inside || at === first)) {
        e.preventDefault();
        last?.focus();
      } else if (!e.shiftKey && (!inside || at === last)) {
        e.preventDefault();
        first?.focus();
      }
    };
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("keydown", onKey);
      if (before instanceof HTMLElement) before.focus();
    };
  }, [open]);

  if (!open) return null;

  return (
    <div
      data-markdown-skip
      className="fixed inset-0 z-overlay flex items-center justify-center p-4 animate-fade-in"
    >
      <button
        type="button"
        aria-label={m.demo_close({}, { locale })}
        tabIndex={-1}
        onClick={() => setOpen(false)}
        className="absolute inset-0 cursor-default bg-background/70 backdrop-blur-sm"
      />
      <div
        ref={card}
        // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- the panel opens, closes and traps focus itself, which a native <dialog> would take over
        role="dialog"
        aria-modal="true"
        aria-labelledby="exit-offer-title"
        className="relative w-full max-w-lg rounded-2xl border border-border bg-card p-8 shadow-showcase"
      >
        <button
          type="button"
          aria-label={m.demo_close({}, { locale })}
          onClick={() => setOpen(false)}
          className="absolute right-4 top-4 rounded-md p-1 text-text-muted hover:bg-hover-subtle hover:text-text-primary"
        >
          <XMarkIcon aria-hidden="true" className="h-5 w-5" />
        </button>
        <h2
          id="exit-offer-title"
          className="text-2xl font-bold tracking-[-0.02em]"
        >
          {m.demo_exit_title({}, { locale })}
        </h2>
        <p className="mt-3 text-[15px] leading-relaxed text-text-secondary">
          {m.demo_exit_body(
            { count: chapters.length, minutes: totalMinutes },
            { locale },
          )}
        </p>
        <div className="mt-8 flex flex-wrap items-center gap-x-6 gap-y-3">
          <ActionButton
            action={{
              label: m.demo_exit_watch({}, { locale }),
              to: watchDemo("demo-exit"),
            }}
            size="lg"
          />
          <button
            type="button"
            onClick={() => setOpen(false)}
            className="text-[15px] font-medium text-text-secondary hover:text-text-primary"
          >
            {m.demo_exit_back({}, { locale })}
          </button>
        </div>
      </div>
    </div>
  );
}

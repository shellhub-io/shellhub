import { useEffect, useRef, useState } from "react";
import { Button } from "@shellhub/design-system/primitives";
import {
  cookieChoice,
  loadTagManager,
  measuresSignUps,
  saveCookieChoice,
  type CookieChoice,
} from "@/utils/tagManager";

const PRIVACY_POLICY_URL = "https://www.shellhub.io/legal/privacy-policy";

/**
 * CookieConsentBanner runs Tag Manager on a sign-up page of a console that measures sign-ups. It
 * loads the container once the visitor accepted cookies, and asks a visitor who has not chosen
 * with the website's banner, reserving its height at the bottom of the page so it covers nothing.
 * On a console that does not measure sign-ups it renders nothing and loads nothing.
 */
export default function CookieConsentBanner() {
  const [choice, setChoice] = useState<CookieChoice | null>(cookieChoice);
  const banner = useRef<HTMLDivElement>(null);
  const asking = measuresSignUps() && choice === null;

  useEffect(() => {
    if (choice === "granted") loadTagManager();
  }, [choice]);

  useEffect(() => {
    if (!asking || !banner.current) return;
    const reserve = () => {
      document.body.style.paddingBottom = `${(banner.current?.offsetHeight ?? 0) + 24}px`;
    };
    reserve();
    window.addEventListener("resize", reserve);
    return () => {
      window.removeEventListener("resize", reserve);
      document.body.style.paddingBottom = "";
    };
  }, [asking]);

  if (!asking) return null;

  const choose = (answer: CookieChoice) => {
    saveCookieChoice(answer);
    setChoice(answer);
  };

  return (
    <div
      ref={banner}
      role="dialog"
      aria-label="Cookie consent"
      className="fixed inset-x-4 bottom-4 z-banner rounded-xl border border-border bg-surface p-5 text-sm shadow-lg sm:inset-x-auto sm:bottom-6 sm:left-6 sm:w-[380px]"
    >
      <p className="leading-relaxed text-text-secondary">
        We use cookies for analytics and to measure our ads. They load only if
        you accept.{" "}
        <a
          href={PRIVACY_POLICY_URL}
          target="_blank"
          rel="noopener noreferrer"
          className="text-primary hover:underline"
        >
          Privacy policy
        </a>
      </p>
      <div className="mt-4 flex gap-3">
        <Button
          variant="secondary"
          className="flex-1"
          onClick={() => choose("denied")}
        >
          Reject all
        </Button>
        <Button
          variant="secondary"
          className="flex-1"
          onClick={() => choose("granted")}
        >
          Accept all
        </Button>
      </div>
    </div>
  );
}

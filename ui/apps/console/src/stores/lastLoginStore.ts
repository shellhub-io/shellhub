import { create } from "zustand";
import { persist } from "zustand/middleware";
import { useAuthStore } from "./authStore";

const MOST_DEVICES = 200;
const MOST_LOGINS = 4;

interface LastLoginState {
  logins: Record<string, string[]>;
  remember: (deviceUid: string, login: string) => void;
}

const keyFor = (deviceUid: string) =>
  `${useAuthStore.getState().userId ?? ""}:${deviceUid}`;

/**
 * The logins this browser got in with on each device or container, by user, last one first, for the
 * friendly interface to offer the next time. It holds the names alone, never a credential, the last
 * four for a device, and forgets the devices used longest ago past two hundred.
 */
export const useLastLoginStore = create<LastLoginState>()(
  persist(
    (set) => ({
      logins: {},
      remember: (deviceUid, login) =>
        set((state) => {
          const key = keyFor(deviceUid);
          const before = state.logins[key] ?? [];
          const mine = [login, ...before.filter((name) => name !== login)];
          const others = Object.entries(state.logins).filter(
            ([known]) => known !== key,
          );
          const logins = [
            ...others,
            [key, mine.slice(0, MOST_LOGINS)] as const,
          ];
          return { logins: Object.fromEntries(logins.slice(-MOST_DEVICES)) };
        }),
    }),
    { name: "shellhub:logins" },
  ),
);

/**
 * The logins the signed-in user got in with on a device, last one first. Empty for a device they
 * never got into from this browser.
 */
export function knownLogins(deviceUid: string): string[] {
  return useLastLoginStore.getState().logins[keyFor(deviceUid)] ?? [];
}

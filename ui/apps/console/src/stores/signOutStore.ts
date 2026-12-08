import { create } from "zustand";
import type { GetProviderSignOutResponse } from "@/client";

interface SignOutState {
  offer: GetProviderSignOutResponse | null;
  ask: (offer: GetProviderSignOutResponse) => void;
  dismiss: () => void;
}

/**
 * The provider sign-out the sign-out dialog is asking about, null while it is closed. Sign-out is
 * started from menus and a palette that close as they do, so the dialog lives with the signed-in
 * routes and its state here.
 */
export const useSignOutStore = create<SignOutState>((set) => ({
  offer: null,
  ask: (offer) => set({ offer }),
  dismiss: () => set({ offer: null }),
}));

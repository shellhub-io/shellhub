import { create } from "zustand";
import type { GetProviderSignOutResponse } from "@/client";

interface SignOutState {
  offer: GetProviderSignOutResponse | null;
  returnTo: string | null;
  ask: (offer: GetProviderSignOutResponse, returnTo: string | null) => void;
  dismiss: () => void;
}

/**
 * The provider sign-out the sign-out dialog is asking about, null while it is closed, and the
 * page the next sign-in returns to, null for the default landing. Sign-out is started from menus
 * and a palette that close as they do, so the dialog lives with the routes and its state here.
 */
export const useSignOutStore = create<SignOutState>((set) => ({
  offer: null,
  returnTo: null,
  ask: (offer, returnTo) => set({ offer, returnTo }),
  dismiss: () => set({ offer: null, returnTo: null }),
}));

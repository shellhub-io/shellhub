import { useInterfaceStore } from "@/stores/interfaceStore";

/**
 * What the interface in use calls the page of SSH identities, for a text that sends someone there.
 * It reads the interface once, so call it while rendering a text, not to follow a change.
 */
export function identitiesName(): string {
  return useInterfaceStore.getState().current === "friendly"
    ? "Identities"
    : "SSH Identities";
}

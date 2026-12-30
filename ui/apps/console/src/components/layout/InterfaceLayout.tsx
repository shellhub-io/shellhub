import FriendlyLayout from "@/components/friendly/FriendlyLayout";
import { useFriendly } from "@/stores/interfaceStore";
import AppLayout from "./AppLayout";

/**
 * The signed-in shell of the interface this browser uses. Changing the interface swaps the whole
 * shell, so an open terminal reconnects to its running session, as it does after a reload.
 */
export default function InterfaceLayout() {
  return useFriendly() ? <FriendlyLayout /> : <AppLayout />;
}

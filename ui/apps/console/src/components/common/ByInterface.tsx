import type { ReactNode } from "react";
import { useFriendly } from "@/stores/interfaceStore";

/**
 * A route whose page the friendly interface draws its own way. A route without one shows the same
 * page in both interfaces.
 */
export default function ByInterface({
  classic,
  friendly,
}: {
  classic: ReactNode;
  friendly: ReactNode;
}) {
  return useFriendly() ? friendly : classic;
}

import {
  Cog6ToothIcon,
  CommandLineIcon,
  CpuChipIcon,
  CreditCardIcon,
} from "@heroicons/react/24/outline";
import { Navigate, useLocation } from "react-router-dom";
import { useNavSectionTitle } from "@/components/layout/navSections";
import SectionedLayout from "@/components/settings/SectionedLayout";
import { features } from "@/edition";
import { useFriendly } from "@/stores/interfaceStore";

/**
 * The namespace settings area, one section per URL under /settings. A link to the billing anchor
 * of the single page that came before lands on the Billing section. In the friendly
 * interface the SSH section is the remote access page, and what is about devices stays here.
 */
export default function SettingsLayout() {
  const sectionTitle = useNavSectionTitle("/settings");
  const friendly = useFriendly();
  const { pathname, hash } = useLocation();
  const sections = [
    { to: "general", label: "General", icon: Cog6ToothIcon },
    friendly
      ? { to: "devices", label: "Devices", icon: CpuChipIcon }
      : { to: "ssh", label: "SSH", icon: CommandLineIcon },
    ...(features().billing
      ? [{ to: "billing", label: "Billing", icon: CreditCardIcon }]
      : []),
  ];

  if (hash === "#billing" && pathname === "/settings" && features().billing) {
    return <Navigate to="billing" replace />;
  }

  return (
    <SectionedLayout
      base="/settings"
      icon={<Cog6ToothIcon className="w-6 h-6" />}
      overline={sectionTitle}
      title="Settings"
      description={
        friendly
          ? "What this namespace is called, and what it asks of its devices"
          : "How this namespace is named, reached over SSH and billed"
      }
      sections={sections}
    />
  );
}

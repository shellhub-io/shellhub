import { CubeIcon } from "@heroicons/react/24/outline";
import PageHeader from "@/components/common/PageHeader";
import ContainerTable from "@/components/containers/ContainerTable";
import { useNavSectionTitle } from "@/components/layout/navSections";

/**
 * The containers page: every container of the namespace, on every device.
 */
export default function Containers() {
  const sectionTitle = useNavSectionTitle("/containers");

  return (
    <div>
      <PageHeader
        icon={<CubeIcon className="w-6 h-6" />}
        overline={sectionTitle}
        title="Containers"
        description="The containers on every device that has Docker"
      />
      <ContainerTable />
    </div>
  );
}

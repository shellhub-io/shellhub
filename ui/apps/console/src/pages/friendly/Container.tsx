import { CubeIcon } from "@heroicons/react/24/outline";
import { useQuery } from "@tanstack/react-query";
import { useParams } from "react-router-dom";
import { getContainerOptions } from "@/client";
import PageLoader from "@/components/common/PageLoader";
import ResourceNotFound from "@/components/common/ResourceNotFound";
import MachinePage from "@/components/friendly/MachinePage";
import { useContainerActionRunner } from "@/hooks/useContainerActionRunner";
import {
  useAddContainerTag,
  useRemoveContainerTag,
  useRenameContainer,
} from "@/hooks/useContainerRequests";

/**
 * One container in the friendly interface.
 */
export default function Container() {
  const { uid } = useParams<{ uid: string }>();
  const {
    data: container,
    isLoading,
    error,
  } = useQuery(getContainerOptions({ path: { uid: uid! } }));
  const rename = useRenameContainer();
  const addTag = useAddContainerTag();
  const removeTag = useRemoveContainerTag();
  const runAction = useContainerActionRunner();

  if (isLoading) return <PageLoader label="Loading container" />;
  if (error || !container)
    return (
      <ResourceNotFound
        icon={CubeIcon}
        resource="Container"
        backTo="/containers"
      />
    );

  return (
    <MachinePage
      kind="container"
      machine={container}
      back={{ to: "/containers", label: "Containers" }}
      rename={rename.mutateAsync}
      addTag={addTag.mutateAsync}
      removeTag={removeTag.mutateAsync}
      runAction={runAction}
    />
  );
}

import { useId, useState, type SubmitEvent } from "react";
import { apiErrorMessage } from "@/api/errors";
import AskDialog from "@/components/friendly/AskDialog";
import {
  useAddDeviceTag,
  useRemoveDeviceTag,
  useRenameDevice,
} from "@/hooks/useDeviceRequests";
import type { NormalizedDevice } from "@/hooks/useDevices";
import { useHasPermission } from "@/hooks/useHasPermission";
import { renameErrorMessage } from "@/utils/rename";
import TagChoices from "./TagChoices";

/**
 * Changes a device's name and tags. Each is its own request: the name goes first, and a refused one
 * leaves the tags as they were. The tags are offered only to whoever may change them.
 */
export default function EditDeviceDialog({
  device,
  onClose,
}: {
  device: NormalizedDevice;
  onClose: () => void;
}) {
  const id = useId();
  const rename = useRenameDevice();
  const addTag = useAddDeviceTag();
  const removeTag = useRemoveDeviceTag();
  const canTag = useHasPermission(["TagCreate", "TagDelete"]);
  const [saved, setSaved] = useState({ name: device.name, tags: device.tags });
  const [name, setName] = useState(device.name);
  const [tags, setTags] = useState(device.tags);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  const wanted = name.trim();
  const added = tags.filter((tag) => !saved.tags.includes(tag));
  const dropped = saved.tags.filter((tag) => !tags.includes(tag));
  const unchanged = wanted === saved.name && !added.length && !dropped.length;

  const saveTags = async () => {
    let now = saved.tags;
    const step = (next: string[]) => {
      now = next;
      setSaved({ name: wanted, tags: next });
    };
    for (const tag of dropped) {
      await removeTag.mutateAsync({ path: { uid: device.uid, name: tag } });
      step(now.filter((other) => other !== tag));
    }
    for (const tag of added) {
      await addTag.mutateAsync({ path: { uid: device.uid, name: tag } });
      step([...now, tag]);
    }
  };

  const save = async (event: SubmitEvent) => {
    event.preventDefault();
    if (busy || !wanted || unchanged) return;
    setBusy(true);
    setFailure(null);
    if (wanted !== saved.name) {
      try {
        await rename.mutateAsync({
          path: { uid: device.uid },
          body: { name: wanted },
        });
        setSaved({ ...saved, name: wanted });
      } catch (error) {
        setFailure(renameErrorMessage(error, "device"));
        setBusy(false);
        return;
      }
    }
    try {
      await saveTags();
      onClose();
    } catch (error) {
      setFailure(`Could not change the tags. ${apiErrorMessage(error)}`);
      setBusy(false);
    }
  };

  return (
    <AskDialog
      title={`Edit ${device.name}`}
      onClose={onClose}
      form={(event) => void save(event)}
      actions={
        <>
          <button
            type="button"
            className="friendly-button"
            disabled={busy}
            onClick={onClose}
          >
            Not now
          </button>
          <button
            type="submit"
            className="friendly-button"
            data-tone="go"
            disabled={busy || !wanted || unchanged}
          >
            Save
          </button>
        </>
      }
    >
      <label htmlFor={id} className="mt-4 block font-medium text-text-primary">
        Name
      </label>
      <input
        id={id}
        data-autofocus
        value={name}
        onChange={(event) => setName(event.target.value)}
        maxLength={63}
        autoComplete="off"
        spellCheck={false}
        className="friendly-input mt-1.5 w-full"
      />
      {canTag && (
        <>
          <p className="mb-2 mt-5 font-medium text-text-primary">Tags</p>
          <TagChoices value={tags} onChange={setTags} />
        </>
      )}
      {failure && (
        <p role="alert" className="mt-3 text-sm text-accent-red">
          {failure}
        </p>
      )}
    </AskDialog>
  );
}

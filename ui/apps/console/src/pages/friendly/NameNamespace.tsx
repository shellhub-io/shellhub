import AccountFooter from "@/components/friendly/AccountFooter";
import QuietScreen from "@/components/friendly/QuietScreen";
import { useNamespaceCreateForm } from "@/hooks/useNamespaceCreateForm";
import { accountDisplayName, useAuthStore } from "@/stores/authStore";
import {
  NAMESPACE_NAME_MAX_LENGTH,
  NAMESPACE_NAME_MIN_LENGTH,
  suggestNamespaceName,
} from "@/utils/validation";

/**
 * The first thing a new account that may create a namespace does: name it. The name starts as one
 * made from the username, so Enter is enough.
 */
export default function NameNamespace() {
  const person = useAuthStore(accountDisplayName);
  const username = useAuthStore((s) => s.user ?? s.username) ?? "";
  const form = useNamespaceCreateForm({
    initialName: suggestNamespaceName(username),
  });

  return (
    <QuietScreen width="xl" footer={<AccountFooter />}>
      <div className="text-center">
        <h1 className="break-words text-3xl font-semibold leading-tight text-text-primary sm:text-4xl">
          Welcome, <bdi>{person}</bdi>
        </h1>

        <form onSubmit={(event) => void form.submit(event)}>
          <label
            htmlFor="namespace-name"
            className="mb-6 mt-2 block text-lg text-text-secondary"
          >
            What do you want to call your namespace? It&apos;s where your
            devices and your team live.
          </label>
          <div className="friendly-ask text-left">
            <input
              id="namespace-name"
              type="text"
              value={form.name}
              maxLength={NAMESPACE_NAME_MAX_LENGTH}
              onChange={(event) =>
                form.changeName(
                  event.target.value.toLowerCase().replace(/\s+/g, "-"),
                )
              }
              placeholder="my-company"
              aria-invalid={!!form.error}
              aria-describedby="namespace-name-note"
              autoComplete="off"
              spellCheck={false}
              className="min-w-0 flex-1 bg-transparent py-2 text-lg text-text-primary outline-none placeholder:text-text-muted"
            />
            <button
              type="submit"
              className="friendly-button"
              data-tone="go"
              disabled={
                form.isPending || form.name.length < NAMESPACE_NAME_MIN_LENGTH
              }
            >
              {form.isPending ? "Creating…" : "Create"}
            </button>
          </div>
          <p
            id="namespace-name-note"
            role="alert"
            className="mt-4 min-h-6 text-accent-red"
          >
            {form.error}
          </p>
        </form>
      </div>
    </QuietScreen>
  );
}

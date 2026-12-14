import RadioGroupField from "@/components/common/fields/RadioGroupField";
import RadioPill from "@/components/common/fields/RadioPill";
import { EXPIRY_OPTIONS } from "@/pages/team/helpers";

/**
 * How long an enrolled key keeps working. The identity modal offers it for a person's key and,
 * through IdentityLifecycleFields, for an automation's, so the choice reads the same for both.
 *
 * expiresIn is an EXPIRY_OPTIONS value as a string ("-1" = never).
 */
export default function KeyExpiryField({
  expiresIn,
  onExpiresInChange,
}: {
  expiresIn: string;
  onExpiresInChange: (value: string) => void;
}) {
  return (
    <RadioGroupField
      label="Expiration"
      value={expiresIn}
      onChange={onExpiresInChange}
      containerClassName="flex flex-wrap gap-1.5"
    >
      {EXPIRY_OPTIONS.map((opt) => (
        <RadioPill
          key={opt.value}
          value={String(opt.value)}
          label={opt.label}
        />
      ))}
    </RadioGroupField>
  );
}

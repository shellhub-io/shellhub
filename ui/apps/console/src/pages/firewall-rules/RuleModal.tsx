import { useWatch } from "react-hook-form";
import { useMutation } from "@tanstack/react-query";
import { INVALID_PATTERN_MESSAGE, isSdkError } from "@/api/errors";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import {
  createFirewallRuleMutation,
  updateFirewallRuleMutation,
  type FirewallRulesResponse,
} from "@/client";
import RadioCard from "@/components/common/fields/RadioCard";
import {
  UserGroupIcon,
  UserIcon as UserIconHero,
  ClipboardDocumentListIcon,
  TagIcon as TagIconHero,
  GlobeAltIcon,
  ComputerDesktopIcon,
  CheckCircleIcon,
  NoSymbolIcon,
  ShieldExclamationIcon,
} from "@heroicons/react/24/outline";
import { DevicesIcon as DevicesIconComponent } from "@shellhub/design-system/primitives";
import FormModal from "@/components/common/FormModal";
import {
  FormInputField,
  FormNumericInput,
  FormRadioGroupField,
  FormTagsSelector,
  FormToggleField,
} from "@/components/common/fields/rhf";
import { useDrawerForm } from "@/hooks/useDrawerForm";
import {
  ruleSchema,
  DEFAULT_VALUES,
  buildRuleBody,
  buildRuleDefaults,
  type RuleFormValues,
} from "./ruleSchema";

const UsersIcon = <UserGroupIcon className="w-4 h-4" />;
const UserIcon = <UserIconHero className="w-4 h-4" />;
const DevicesIcon = <DevicesIconComponent className="w-4 h-4" />;
const HostnameIcon = <ClipboardDocumentListIcon className="w-4 h-4" />;
const TagIcon = <TagIconHero className="w-4 h-4" />;
const GlobeIcon = <GlobeAltIcon className="w-4 h-4" />;
const IpIcon = <ComputerDesktopIcon className="w-4 h-4" />;

/**
 * Creates or edits a firewall rule. Given editRule it edits that one, otherwise it creates.
 */
export default function RuleModal({
  open,
  editRule,
  onClose,
}: {
  open: boolean;
  editRule: FirewallRulesResponse | null;
  onClose: () => void;
}) {
  const invalidateRules = useInvalidateByIds("getFirewallRules");
  const createRule = useMutation({
    ...createFirewallRuleMutation(),
    onSuccess: invalidateRules,
  });
  const updateRule = useMutation({
    ...updateFirewallRuleMutation(),
    onSuccess: invalidateRules,
  });
  const isEdit = !!editRule;

  const form = useDrawerForm(
    open,
    ruleSchema,
    editRule ? buildRuleDefaults(editRule) : DEFAULT_VALUES,
  );
  const { control, setError } = form;

  const sourceIpOption = useWatch({ control, name: "sourceIpOption" });
  const usernameOption = useWatch({ control, name: "usernameOption" });
  const filterOption = useWatch({ control, name: "filterOption" });

  const onSubmit = async (values: RuleFormValues) => {
    const body = buildRuleBody(values);
    try {
      if (isEdit && editRule) {
        await updateRule.mutateAsync({ path: { id: editRule.id }, body });
      } else {
        await createRule.mutateAsync({ body });
      }
      onClose();
    } catch (err: unknown) {
      setError("root", {
        message:
          isSdkError(err) && err.status === 400
            ? INVALID_PATTERN_MESSAGE
            : `Failed to ${isEdit ? "update" : "create"} rule`,
      });
    }
  };

  return (
    <FormModal
      size="lg"
      form={form}
      onSubmit={onSubmit}
      open={open}
      onClose={onClose}
      icon={<ShieldExclamationIcon />}
      title={isEdit ? "Edit firewall rule" : "New firewall rule"}
      description="Allow or deny connections by source IP, username and device."
      submitLabel={isEdit ? "Save changes" : "Create rule"}
    >
      <FormToggleField name="active" control={control} label="Status" />

      <FormNumericInput
        name="priority"
        control={control}
        id="rule-priority"
        label="Priority"
        placeholder="e.g. 100"
        hint="Lower values are evaluated first. Must be greater than 0."
      />

      <FormRadioGroupField<RuleFormValues>
        name="action"
        control={control}
        label="Policy"
      >
        <RadioCard
          value="allow"
          icon={<CheckCircleIcon className="w-4 h-4" />}
          label="Allow"
          description="Permit the connection when this rule matches."
        />
        <RadioCard
          value="deny"
          icon={<NoSymbolIcon className="w-4 h-4" />}
          label="Deny"
          description="Block the connection when this rule matches."
        />
      </FormRadioGroupField>

      <div>
        <FormRadioGroupField<RuleFormValues>
          name="sourceIpOption"
          control={control}
          label="Source IP"
        >
          <RadioCard
            value="all"
            icon={GlobeIcon}
            label="All source IPs"
            description="Match connections from any IP address."
          />
          <RadioCard
            value="restrict"
            icon={IpIcon}
            label="Restrict with regexp"
            description="Match connections from IPs the whole pattern matches."
          />
        </FormRadioGroupField>
        {sourceIpOption === "restrict" && (
          <div className="mt-2">
            <FormInputField
              name="sourceIp"
              control={control}
              id="rule-source-ip-pattern"
              label="Source IP pattern"
              hideLabel
              placeholder="e.g. 192\.168\.1\..*"
              variant="mono"
            />
          </div>
        )}
      </div>

      <div>
        <FormRadioGroupField<RuleFormValues>
          name="usernameOption"
          control={control}
          label="Username"
        >
          <RadioCard
            value="all"
            icon={UsersIcon}
            label="All users"
            description="Match connections for any username."
          />
          <RadioCard
            value="restrict"
            icon={UserIcon}
            label="Restrict with regexp"
            description="Match connections for usernames the whole pattern matches."
          />
        </FormRadioGroupField>
        {usernameOption === "restrict" && (
          <div className="mt-2">
            <FormInputField
              name="username"
              control={control}
              id="rule-username-pattern"
              label="Username pattern"
              hideLabel
              placeholder="e.g. root"
              variant="mono"
            />
          </div>
        )}
      </div>

      <div>
        <FormRadioGroupField<RuleFormValues>
          name="filterOption"
          control={control}
          label="Device filter"
        >
          <RadioCard
            value="all"
            icon={DevicesIcon}
            label="All devices"
            description="Match connections to any device in the namespace."
          />
          <RadioCard
            value="hostname"
            icon={HostnameIcon}
            label="Filter by hostname"
            description="Restrict to devices whose whole name the pattern matches."
          />
          <RadioCard
            value="tags"
            icon={TagIcon}
            label="Filter by tags"
            description="Restrict to devices matching specific tags."
          />
        </FormRadioGroupField>
        {filterOption === "hostname" && (
          <div className="mt-2">
            <FormInputField
              name="hostname"
              control={control}
              id="rule-hostname-pattern"
              label="Hostname pattern"
              hideLabel
              placeholder="e.g. web-.*"
              variant="mono"
            />
          </div>
        )}
        {filterOption === "tags" && (
          <div className="mt-2">
            <FormTagsSelector
              name="tags"
              control={control}
              id="rule-filter-tags"
              label="Filter by tags"
              withValues
              hint="A device carrying any of these tags matches. Give a tag a value to match only devices holding it."
            />
          </div>
        )}
      </div>
    </FormModal>
  );
}

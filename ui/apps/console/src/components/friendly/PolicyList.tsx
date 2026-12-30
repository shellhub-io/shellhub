import type { ReactNode } from "react";
import type { AccessPolicy } from "@/client";
import PolicySentence from "./PolicySentence";
import {
  NO_EFFECT,
  policyConditions,
  policyWords,
  type SubjectNames,
} from "./policyWords";
import StatementRow from "./StatementRow";

/**
 * The access policies as sentences, each under its name: who can log in where and as whom, then its
 * conditions. A sentence links to its policy; actions draws what sits beside it. A policy whose
 * subject reaches nobody says that it has no effect.
 */
export default function PolicyList({
  policies,
  names,
  actions,
}: {
  policies: AccessPolicy[];
  names: SubjectNames;
  actions: (policy: AccessPolicy) => ReactNode;
}) {
  return (
    <ul className="friendly-rows">
      {policies.map((policy) => {
        return (
          <StatementRow
            key={policy.id}
            state={policy.action === "deny" ? "bad" : "on"}
            title={policy.name}
            to={`/access-policies/${policy.id}`}
            facts={policyConditions(policy)}
            warning={!policy.subject_matches && NO_EFFECT}
            actions={actions(policy)}
          >
            <PolicySentence words={policyWords(policy, names)} />
          </StatementRow>
        );
      })}
    </ul>
  );
}

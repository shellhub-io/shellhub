import { useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import type { AccessPolicy } from "@/client";
import DataTable, { type Column } from "@/components/common/DataTable";
import {
  NO_EFFECT,
  policyConditions,
  policyWords,
  type PolicyWords,
  type SubjectNames,
} from "./policyWords";

type SortField = "who" | "where" | "as";

interface Row {
  policy: AccessPolicy;
  words: PolicyWords;
  conditions: string[];
}

const COLUMNS: Column<Row>[] = [
  {
    key: "who",
    header: "Who",
    sortable: true,
    render: ({ policy, words }) => (
      <div className="flex items-center gap-3">
        <span
          className="friendly-dot"
          data-state={policy.action === "deny" ? "bad" : "on"}
        />
        <div className="min-w-0">
          <p className="text-text-primary">
            <Link
              to={`/access-policies/${policy.id}`}
              className="break-words font-semibold after:absolute after:inset-0 group-hover:underline"
            >
              <bdi>{words.who}</bdi>
            </Link>
          </p>
          <p className="break-words text-sm text-text-muted">{policy.name}</p>
          {!policy.subject_matches && (
            <p className="text-sm text-accent-red">{NO_EFFECT}</p>
          )}
        </div>
      </div>
    ),
  },
  {
    key: "where",
    header: "Devices",
    sortable: true,
    render: ({ words }) => (
      <span className="break-words text-text-primary">
        <span className="text-text-secondary">{words.can}</span>{" "}
        <b className="font-semibold">{words.where}</b>
      </span>
    ),
  },
  {
    key: "as",
    header: "Login",
    sortable: true,
    render: ({ words }) => (
      <span className="break-words text-text-primary">
        <span className="text-text-secondary">as</span>{" "}
        <b className="font-semibold">{words.as}</b>
      </span>
    ),
  },
];

const CONDITIONS: Column<Row> = {
  key: "conditions",
  header: "Conditions",
  render: ({ conditions }) => (
    <div className="break-words text-sm text-text-secondary">
      {conditions.map((condition) => (
        <p key={condition}>{condition}</p>
      ))}
    </div>
  ),
};

/**
 * The access policies as sentences broken into columns: a row still reads left to right as who can
 * log in where and as whom, and a column compares the policies. They keep the order given until a
 * header is chosen, and a third press on it returns to that order. The conditions have a column
 * only when some policy has one. The whole row is the link to its
 * policy; actions draws what sits at its end.
 */
export default function PolicyTable({
  policies,
  names,
  actions,
}: {
  policies: AccessPolicy[];
  names: SubjectNames;
  actions: (policy: AccessPolicy) => ReactNode;
}) {
  const [sort, setSort] = useState<{ field: SortField; desc: boolean }>();
  const rows = policies.map((policy) => ({
    policy,
    words: policyWords(policy, names),
    conditions: policyConditions(policy),
  }));
  const sorted = sort
    ? [...rows].sort(
        (a, b) =>
          a.words[sort.field].localeCompare(b.words[sort.field], "en") *
          (sort.desc ? -1 : 1),
      )
    : rows;

  const sortBy = (key: string) => {
    const field = key as SortField;
    if (sort?.field !== field) setSort({ field, desc: false });
    else setSort(sort.desc ? undefined : { field, desc: true });
  };

  return (
    <DataTable
      label="Access policies"
      columns={[
        ...COLUMNS,
        ...(rows.some((row) => row.conditions.length > 0) ? [CONDITIONS] : []),
        {
          key: "actions",
          header: "",
          render: ({ policy }) => (
            <div className="friendly-actions relative flex justify-end">
              {actions(policy)}
            </div>
          ),
        },
      ]}
      data={sorted}
      rowKey={({ policy }) => policy.id}
      rowClassName={() => "relative hover:bg-hover-subtle"}
      sortField={sort?.field}
      sortOrder={sort?.desc ? "desc" : "asc"}
      onSort={sortBy}
    />
  );
}

import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { AccessPolicy } from "@/client";
import { mockAccessPolicy, mockTag } from "@/tests/factories";
import { createTestWrapper } from "@/tests/wrapper";
import PolicyTable from "../PolicyTable";

const everyone = mockAccessPolicy({
  id: "everyone",
  name: "Everyone in",
  subject: { type: "all-members", value: "" },
  filter: { all: true, tags: [] },
  logins: ["root"],
});
const operators = mockAccessPolicy({
  id: "operators",
  name: "Operators on production",
  subject: { type: "role", value: "operator" },
  filter: { all: false, tags: [mockTag({ name: "production" })] },
  logins: ["deploy"],
});

function renderTable(policies: AccessPolicy[]) {
  const onDelete = vi.fn<(policy: AccessPolicy) => void>();
  render(
    <PolicyTable
      policies={policies}
      names={{ memberEmail: () => undefined, apiKeyName: () => undefined }}
      actions={(policy) => (
        <button type="button" onClick={() => onDelete(policy)}>
          Delete {policy.name}
        </button>
      )}
    />,
    { wrapper: createTestWrapper({ initialEntries: ["/access-policies"] }) },
  );
  return { onDelete };
}

const logins = () =>
  screen
    .getAllByRole("row")
    .slice(1)
    .map((row) => within(row).getAllByRole("cell")[2].textContent);

describe("PolicyTable", () => {
  it("sorts by a header, reverses it, then returns to the order given", async () => {
    const user = userEvent.setup();
    renderTable([everyone, operators]);
    expect(logins()).toEqual(["as root", "as deploy"]);

    const header = screen.getByRole("button", { name: "Sort by Login" });
    await user.click(header);
    expect(logins()).toEqual(["as deploy", "as root"]);
    await user.click(header);
    expect(logins()).toEqual(["as root", "as deploy"]);
    expect(screen.getByRole("columnheader", { name: "Login" })).toHaveAttribute(
      "aria-sort",
      "descending",
    );
    await user.click(header);
    expect(screen.getByRole("columnheader", { name: "Login" })).toHaveAttribute(
      "aria-sort",
      "none",
    );
  });

  it("links a row to its policy and hands an action that policy", async () => {
    const user = userEvent.setup();
    const { onDelete } = renderTable([operators]);

    expect(
      screen.getByRole("link", { name: "Anyone with the operator role" }),
    ).toHaveAttribute("href", "/access-policies/operators");

    await user.click(
      screen.getByRole("button", { name: "Delete Operators on production" }),
    );
    expect(onDelete).toHaveBeenCalledWith(operators);
  });

  it("has a conditions column only when a policy has one", () => {
    renderTable([everyone]);
    expect(
      screen.queryByRole("columnheader", { name: "Conditions" }),
    ).not.toBeInTheDocument();

    renderTable([mockAccessPolicy({ source_ip: ["10.0.0.0/8"] })]);
    expect(
      screen.getByRole("columnheader", { name: "Conditions" }),
    ).toBeInTheDocument();
  });
});

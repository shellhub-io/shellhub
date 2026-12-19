import { render, screen } from "@testing-library/react";
import type { ComponentProps } from "react";
import { describe, it, expect, vi } from "vitest";
import ApiKeyList from "@/components/common/ApiKeyList";
import type { Column } from "@/components/common/DataTable";

type Key = { name: string; expired: boolean };

const COLUMNS: Column<Key>[] = [
  { key: "name", header: "Name", render: (key) => key.name },
];

function renderList(
  overrides: Partial<ComponentProps<typeof ApiKeyList<Key>>> = {},
) {
  return render(
    <ApiKeyList<Key>
      columns={COLUMNS}
      keys={[]}
      totalCount={0}
      isExpired={(key) => key.expired}
      error={null}
      isLoading={false}
      isPlaceholderData={false}
      loadingMessage="Loading test keys..."
      emptyTitle="No test keys yet"
      emptyHint="Generate one to begin"
      page={1}
      totalPages={1}
      onPageChange={vi.fn()}
      {...overrides}
    />,
  );
}

describe("ApiKeyList", () => {
  it.each([
    [0, "0 keys"],
    [1, "1 key"],
    [2, "2 keys"],
  ])("counts %i keys as %s", (totalCount, text) => {
    renderList({ totalCount });

    expect(screen.getByText(text)).toBeInTheDocument();
  });

  it("shows the empty state when there are no keys", () => {
    renderList();

    expect(screen.getByText("No test keys yet")).toBeInTheDocument();
    expect(screen.getByText("Generate one to begin")).toBeInTheDocument();
  });

  it("marks the rows of expired keys", () => {
    renderList({
      keys: [
        { name: "old", expired: true },
        { name: "new", expired: false },
      ],
      totalCount: 2,
    });

    expect(screen.getByRole("row", { name: "old" })).toHaveClass(
      "border-l-accent-red/50",
    );
    expect(screen.getByRole("row", { name: "new" })).toHaveClass(
      "border-l-transparent",
    );
  });

  it("shows the list error", () => {
    renderList({ error: new Error("boom") });

    expect(
      screen.getByText("Something went wrong. Please try again."),
    ).toBeInTheDocument();
  });

  it("renders the action beside the count", () => {
    renderList({ action: <button type="button">Generate</button> });

    expect(
      screen.getByRole("button", { name: "Generate" }),
    ).toBeInTheDocument();
  });
});

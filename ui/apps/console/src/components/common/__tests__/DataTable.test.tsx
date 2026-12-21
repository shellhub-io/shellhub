import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, it, expect, vi, beforeEach } from "vitest";
import DataTable, { type Column } from "../DataTable";

type Row = { id: string; name: string };

const COLUMNS: Column<Row>[] = [
  { key: "id", header: "ID", render: (row) => row.id },
  { key: "name", header: "Name", render: (row) => row.name },
];

const SORTABLE_COLUMNS: Column<Row>[] = [
  { key: "id", header: "ID", sortable: true, render: (row) => row.id },
  { key: "name", header: "Name", sortable: false, render: (row) => row.name },
];

const ROWS: Row[] = [
  { id: "1", name: "Alice" },
  { id: "2", name: "Bob" },
];

interface RenderOptions {
  columns?: Column<Row>[];
  data?: Row[];
  page?: number;
  totalPages?: number;
  totalCount?: number;
  itemLabel?: string;
  onPageChange?: (page: number) => void;
  sortField?: string;
  sortOrder?: "asc" | "desc";
  onSort?: (field: string) => void;
  onRowClick?: (row: Row) => void;
  rowClassName?: (row: Row) => string | undefined;
  isLoading?: boolean;
  isPlaceholderData?: boolean;
  loadingMessage?: string;
  emptyState?: React.ReactNode;
  emptyMessage?: string;
  noWrapper?: boolean;
  label?: string;
}

function renderTable(options: RenderOptions = {}) {
  const { columns = COLUMNS, data = ROWS, ...rest } = options;

  return render(
    <DataTable<Row>
      columns={columns}
      data={data}
      rowKey={(row) => row.id}
      {...rest}
    />,
  );
}

function dataRows() {
  return screen.getAllByRole("row").slice(1);
}

beforeEach(() => {
  vi.clearAllMocks();
});

describe("DataTable", () => {
  it("renders a header per column and a row per data item", () => {
    renderTable();
    expect(
      screen.getByRole("columnheader", { name: "ID" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("columnheader", { name: "Name" }),
    ).toBeInTheDocument();
    expect(screen.getAllByRole("row")).toHaveLength(ROWS.length + 1);
    expect(screen.getByText("Alice")).toBeInTheDocument();
    expect(screen.getByText("Bob")).toBeInTheDocument();
  });

  describe("loading state", () => {
    it.each([
      [undefined, "Loading..."],
      ["Fetching data…", "Fetching data…"],
    ])("loadingMessage=%s shows '%s'", (loadingMessage, expected) => {
      renderTable({ isLoading: true, data: [], loadingMessage });
      expect(screen.getByRole("status")).toBeInTheDocument();
      expect(screen.getByText(expected)).toBeInTheDocument();
    });

    it("does NOT show spinner when isLoading is true but data is non-empty", () => {
      renderTable({ isLoading: true, data: ROWS });
      expect(screen.queryByRole("status")).not.toBeInTheDocument();
    });
  });

  describe("placeholder data", () => {
    it.each(["Enter", " "])(
      "ignores %s pressed on a placeholder row",
      async (key) => {
        const onRowClick = vi.fn();
        renderTable({ isPlaceholderData: true, onRowClick });

        const row = dataRows()[0];
        expect(row).not.toHaveAttribute("tabindex");
        // eslint-disable-next-line testing-library/prefer-user-event -- a placeholder row takes no focus, so only a direct dispatch reaches its keydown handler
        fireEvent.keyDown(row, { key });

        expect(onRowClick).not.toHaveBeenCalled();
      },
    );

    it("marks the table busy", () => {
      renderTable({ isPlaceholderData: true });
      expect(screen.getByRole("table")).toHaveAttribute("aria-busy", "true");
    });

    it("ignores clicks on a placeholder row", async () => {
      const user = userEvent.setup();
      const onRowClick = vi.fn();
      renderTable({ isPlaceholderData: true, onRowClick });

      await user.click(dataRows()[0]);

      expect(onRowClick).not.toHaveBeenCalled();
    });

    it("takes placeholder rows out of the tab order", () => {
      renderTable({ isPlaceholderData: true, onRowClick: vi.fn() });
      dataRows().forEach((row) => expect(row).not.toHaveAttribute("tabindex"));
    });

    it("shows the loader, not the empty state, when the placeholder is empty", () => {
      renderTable({ isPlaceholderData: true, data: [] });
      expect(screen.getByRole("status")).toBeInTheDocument();
    });

    it("is not busy once the data is real", () => {
      renderTable();
      expect(screen.getByRole("table")).not.toHaveAttribute("aria-busy");
    });
  });

  describe("empty state", () => {
    it.each([
      [undefined, "No data available"],
      ["Nothing here yet.", "Nothing here yet."],
    ])("emptyMessage=%s shows '%s'", (emptyMessage, expected) => {
      renderTable({ data: [], emptyMessage });
      expect(screen.getByText(expected)).toBeInTheDocument();
    });

    it("uses emptyState over emptyMessage when both are provided", () => {
      renderTable({
        data: [],
        emptyMessage: "Should not appear",
        emptyState: <span data-testid="node-wins">Node wins</span>,
      });
      expect(screen.getByTestId("node-wins")).toBeInTheDocument();
      expect(screen.queryByText("Should not appear")).not.toBeInTheDocument();
    });

    it("uses colSpan equal to the number of columns on the empty cell", () => {
      renderTable({ data: [] });
      expect(
        screen.getByRole("cell", { name: "No data available" }),
      ).toHaveAttribute("colspan", String(COLUMNS.length));
    });
  });

  describe("row click", () => {
    it("calls onRowClick with the correct row when clicked", async () => {
      const user = userEvent.setup();
      const onRowClick = vi.fn();
      renderTable({ onRowClick });
      await user.click(screen.getByRole("row", { name: /Alice/ }));
      expect(onRowClick).toHaveBeenCalledWith(ROWS[0]);
    });

    it.each([
      ["provided", vi.fn(), "0"],
      ["undefined", undefined, null],
    ])("onRowClick %s sets tabindex to %s", (_label, onRowClick, expected) => {
      renderTable({ onRowClick });
      dataRows().forEach((row) => {
        if (expected === null) expect(row).not.toHaveAttribute("tabindex");
        else expect(row).toHaveAttribute("tabindex", expected);
      });
    });

    it.each([
      ["Enter", true],
      [" ", true],
      ["Tab", false],
    ] as const)(
      "pressing %s on a row activates it: %s",
      async (key, activates) => {
        const user = userEvent.setup();
        const onRowClick = vi.fn();
        renderTable({ onRowClick });
        dataRows()[0].focus();
        await user.keyboard(key === " " ? " " : `{${key}}`);
        if (activates) expect(onRowClick).toHaveBeenCalledWith(ROWS[0]);
        else expect(onRowClick).not.toHaveBeenCalled();
      },
    );

    it("leaves Enter on a control inside the row to that control", async () => {
      const user = userEvent.setup();
      const onRowClick = vi.fn();
      const onOpen = vi.fn();
      renderTable({
        onRowClick,
        columns: [
          {
            key: "open",
            header: "Open",
            render: (row) => (
              <button
                type="button"
                onClick={(e) => {
                  e.stopPropagation();
                  onOpen(row);
                }}
              >
                Open {row.name}
              </button>
            ),
          },
        ],
      });

      screen.getByRole("button", { name: "Open Alice" }).focus();
      await user.keyboard("{Enter}");

      expect(onOpen).toHaveBeenCalledWith(ROWS[0]);
      expect(onRowClick).not.toHaveBeenCalled();
    });
  });

  it("applies the class returned by rowClassName to each row", () => {
    renderTable({
      rowClassName: (row) => (row.id === "1" ? "row-highlight" : undefined),
    });
    expect(dataRows()[0].className).toContain("row-highlight");
    expect(dataRows()[1].className).not.toContain("row-highlight");
  });

  describe("pagination", () => {
    it.each([
      ["page, totalPages and onPageChange are all undefined", {}],
      ["totalPages <= 1", { page: 1, totalPages: 1, onPageChange: vi.fn() }],
    ])("does not render pagination when %s", (_label, options) => {
      renderTable(options);
      expect(screen.queryByText("Prev")).not.toBeInTheDocument();
      expect(screen.queryByText("Next")).not.toBeInTheDocument();
    });

    it.each([
      ["Next", 1, 2],
      ["Prev", 2, 1],
    ])(
      "clicking %s from page %i calls onPageChange with %i",
      async (button, page, expected) => {
        const user = userEvent.setup();
        const onPageChange = vi.fn();
        renderTable({ page, totalPages: 3, totalCount: 25, onPageChange });
        await user.click(screen.getByText(button));
        expect(onPageChange).toHaveBeenCalledWith(expected);
      },
    );

    it.each([
      [1, "Prev", "Next"],
      [3, "Next", "Prev"],
    ])(
      "on page %i of 3, %s is disabled and %s is not",
      (page, disabled, enabled) => {
        renderTable({
          page,
          totalPages: 3,
          totalCount: 25,
          onPageChange: vi.fn(),
        });
        expect(screen.getByText(disabled)).toBeDisabled();
        expect(screen.getByText(enabled)).not.toBeDisabled();
      },
    );
  });

  describe("sorting", () => {
    it("renders a sort button only for sortable columns", () => {
      renderTable({ columns: SORTABLE_COLUMNS, onSort: vi.fn() });
      expect(
        screen.getByRole("button", { name: /sort by id/i }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: /sort by name/i }),
      ).not.toBeInTheDocument();
    });

    it("does not render sort buttons when onSort is not provided", () => {
      renderTable({ columns: SORTABLE_COLUMNS });
      expect(
        screen.queryByRole("button", { name: /sort by/i }),
      ).not.toBeInTheDocument();
    });

    it("calls onSort with the column key when sort button is clicked", async () => {
      const user = userEvent.setup();
      const onSort = vi.fn();
      renderTable({ columns: SORTABLE_COLUMNS, onSort });
      await user.click(screen.getByRole("button", { name: /sort by id/i }));
      expect(onSort).toHaveBeenCalledWith("id");
    });

    it.each([
      ["asc", "ascending"],
      ["desc", "descending"],
      [undefined, "none"],
    ] as const)(
      "sortOrder=%s sets aria-sort='%s' on the sorted column",
      (sortOrder, expected) => {
        renderTable({
          columns: SORTABLE_COLUMNS,
          onSort: vi.fn(),
          sortField: "id",
          sortOrder,
        });
        expect(
          screen.getByRole("columnheader", { name: /id/i }),
        ).toHaveAttribute("aria-sort", expected);
      },
    );

    it("sets aria-sort='none' on a sortable column that is not the active sort field", () => {
      renderTable({
        columns: SORTABLE_COLUMNS.map((column) => ({
          ...column,
          sortable: true,
        })),
        onSort: vi.fn(),
        sortField: "name",
        sortOrder: "asc",
      });
      expect(screen.getByRole("columnheader", { name: /id/i })).toHaveAttribute(
        "aria-sort",
        "none",
      );
    });

    it("does not set aria-sort on non-sortable columns", () => {
      renderTable({
        columns: SORTABLE_COLUMNS,
        onSort: vi.fn(),
        sortField: "id",
        sortOrder: "asc",
      });
      expect(
        screen.getByRole("columnheader", { name: "Name" }),
      ).not.toHaveAttribute("aria-sort");
    });
  });

  it.each([
    ["Users", "Users"],
    [undefined, null],
  ])("label=%s sets the table's accessible name to %s", (label, expected) => {
    renderTable({ label });
    if (expected === null) {
      expect(screen.getByRole("table")).not.toHaveAttribute("aria-label");
    } else {
      expect(screen.getByRole("table", { name: expected })).toBeInTheDocument();
    }
  });
});

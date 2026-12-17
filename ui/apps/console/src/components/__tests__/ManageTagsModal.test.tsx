import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, within, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server, setTags, jsonWithTotal } from "@/tests/msw";
import { mockTag } from "@/tests/factories";
import { createTestWrapper } from "@/tests/wrapper";
import { seedAuthStore } from "@/tests/seedAuthStore";
import ManageTagsModal from "@/components/ManageTagsModal";

async function confirmDelete(name: string) {
  const user = userEvent.setup();
  const onTagDeleted = vi.fn();

  render(
    <ManageTagsModal open onClose={vi.fn()} onTagDeleted={onTagDeleted} />,
    {
      wrapper: createTestWrapper(),
    },
  );

  await screen.findByText(name);
  await user.click(screen.getByTitle("Delete"));

  const dialog = await screen.findByRole("dialog", { name: "Delete tag" });
  await user.click(within(dialog).getByRole("button", { name: "Delete tag" }));

  return { dialog, onTagDeleted };
}

describe("ManageTagsModal", () => {
  beforeEach(() => {
    seedAuthStore();
    setTags(["production"]);
  });

  it("names what holds a tag the server refuses to delete", async () => {
    server.use(
      http.delete("*/api/tags/:name", () =>
        HttpResponse.json(
          {
            message: "tag in use",
            fields: {
              name: 'public key "deploy", access policy "operators"',
            },
          },
          { status: 409 },
        ),
      ),
    );

    const { dialog, onTagDeleted } = await confirmDelete("production");

    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      '"production" is held by public key "deploy", access policy "operators". Remove it from there before deleting the tag.',
    );
    expect(onTagDeleted).not.toHaveBeenCalled();
  });

  it("says the delete failed when the server gives no reason", async () => {
    server.use(
      http.delete(
        "*/api/tags/:name",
        () => new HttpResponse(null, { status: 500 }),
      ),
    );

    const { dialog } = await confirmDelete("production");

    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      'Failed to delete "production".',
    );
  });

  it("closes the dialog once the tag is deleted", async () => {
    server.use(
      http.delete(
        "*/api/tags/:name",
        () => new HttpResponse(null, { status: 204 }),
      ),
    );

    const { onTagDeleted } = await confirmDelete("production");

    await vi.waitFor(() =>
      expect(onTagDeleted).toHaveBeenCalledWith("production"),
    );
    await waitFor(() =>
      expect(
        screen.queryByRole("dialog", { name: "Delete tag" }),
      ).not.toBeInTheDocument(),
    );
  });

  it("finds tags by fuzzy search, names containing the search first", async () => {
    setTags(["site", "serial-number", "rack", "server"]);
    const user = userEvent.setup();
    render(<ManageTagsModal open onClose={vi.fn()} />, {
      wrapper: createTestWrapper(),
    });
    await screen.findByText("rack");

    await user.type(screen.getByLabelText("Search tags"), "srl");

    expect(screen.getByText("serial-number")).toBeInTheDocument();
    expect(screen.queryByText("rack")).not.toBeInTheDocument();
    expect(screen.queryByText("site")).not.toBeInTheDocument();

    await user.clear(screen.getByLabelText("Search tags"));
    await user.type(screen.getByLabelText("Search tags"), "se");
    const names = screen
      .getAllByText(/^(site|serial-number|rack|server)$/)
      .map((el) => el.textContent);
    expect(names).toEqual(["serial-number", "server", "site"]);
  });

  it("says when no tag matches the search", async () => {
    const user = userEvent.setup();
    render(<ManageTagsModal open onClose={vi.fn()} />, {
      wrapper: createTestWrapper(),
    });
    await screen.findByText("production");

    await user.type(screen.getByLabelText("Search tags"), "zzz");

    expect(screen.getByText(/No tags match/)).toHaveTextContent(
      "No tags match \u201czzz\u201d.",
    );
  });

  it("lists the tags past the first page", async () => {
    server.use(
      http.get("*/api/tags", ({ request }) => {
        const page = new URL(request.url).searchParams.get("page");
        return page === "2"
          ? jsonWithTotal([mockTag({ name: "on-page-two" })], 101)
          : jsonWithTotal(
              Array.from({ length: 100 }, (_, i) =>
                mockTag({ name: `tag-${i}` }),
              ),
              101,
            );
      }),
    );
    render(<ManageTagsModal open onClose={vi.fn()} />, {
      wrapper: createTestWrapper(),
    });

    expect(await screen.findByText("on-page-two")).toBeInTheDocument();
  });
});

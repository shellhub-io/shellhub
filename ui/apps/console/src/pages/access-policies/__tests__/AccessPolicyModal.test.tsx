import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { createTestWrapper } from "@/tests/wrapper";
import { mockAccessPolicy, mockNamespace, mockTag } from "@/tests/factories";
import { seedAuthStore, VALID_JWT } from "@/tests/seedAuthStore";
import { server } from "@/tests/msw";
import { defaultHandlers } from "@/tests/handlers";
import AccessPolicyModal from "../AccessPolicyModal";

vi.mock("@/components/common/Modal", async () => ({
  default: (await import("@/tests/mocks")).MockModal,
}));

let createBody: unknown = null;
let updateBody: unknown = null;

beforeEach(() => {
  createBody = null;
  updateBody = null;
  server.use(
    ...defaultHandlers,
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(mockNamespace()),
    ),
    http.get("*/api/auth/token/:tenant", () =>
      HttpResponse.json({ token: VALID_JWT, role: "owner" }),
    ),
    http.get("*/api/namespaces/api-key", () => HttpResponse.json([])),
    http.get("*/api/tags", () => HttpResponse.json([])),
    http.post("*/api/access-policies", async ({ request }) => {
      createBody = await request.json();
      return HttpResponse.json({ id: "p1" });
    }),
    http.put("*/api/access-policies/:id", async ({ request }) => {
      updateBody = await request.json();
      return HttpResponse.json({ id: "p1" });
    }),
  );
  seedAuthStore();
});

describe("AccessPolicyModal", () => {
  it("saves All devices as an explicit all", async () => {
    const user = userEvent.setup();

    render(<AccessPolicyModal open editPolicy={null} onClose={vi.fn()} />, {
      wrapper: createTestWrapper({ initialEntries: ["/"] }),
    });

    await user.type(screen.getByLabelText(/name/i), "everywhere");
    await user.click(screen.getByRole("button", { name: /create|save/i }));

    await waitFor(() => expect(createBody).not.toBeNull());

    expect((createBody as Record<string, unknown>).filter).toEqual({
      all: true,
    });
  });

  it.each([
    {
      option: "All devices",
      filter: { all: true, tags: [] },
      sent: { all: true },
    },
    {
      option: "its tags",
      filter: { all: false, tags: [mockTag({ name: "production" })] },
      sent: { tags: ["production"] },
    },
    {
      option: "a tag value",
      filter: {
        all: false,
        tags: [mockTag({ name: "site", value: "lisbon" })],
      },
      sent: { tags: ["site=lisbon"] },
    },
  ])("reopens a policy on $option", async ({ filter, sent }) => {
    const user = userEvent.setup();

    render(
      <AccessPolicyModal
        open
        editPolicy={mockAccessPolicy({ filter })}
        onClose={vi.fn()}
      />,
      { wrapper: createTestWrapper({ initialEntries: ["/"] }) },
    );

    await user.click(screen.getByRole("button", { name: /save/i }));

    await waitFor(() => expect(updateBody).not.toBeNull());

    expect((updateBody as Record<string, unknown>).filter).toEqual(sent);
  });

  it("saves an API key as the subject, by id", async () => {
    const user = userEvent.setup();

    server.use(
      http.get("*/api/namespaces/api-key", () =>
        HttpResponse.json([
          {
            id: "c629572a-b643-4301-90fe-4572b00d007e",
            name: "ci-deploy",
            tenant_id: "00000000-0000-4000-0000-000000000000",
            role: "administrator",
            expires_in: -1,
            created_at: "2024-01-01T00:00:00Z",
            updated_at: "2024-01-01T00:00:00Z",
          },
        ]),
      ),
    );

    render(<AccessPolicyModal open editPolicy={null} onClose={vi.fn()} />, {
      wrapper: createTestWrapper({ initialEntries: ["/"] }),
    });

    await user.type(screen.getByLabelText(/name/i), "ci reaches prod");
    await user.click(
      await screen.findByRole("button", { name: /all members/i }),
    );
    await user.click(await screen.findByRole("button", { name: /api keys/i }));
    await user.click(await screen.findByText("ci-deploy"));
    await user.click(screen.getByRole("button", { name: /create|save/i }));

    await waitFor(() => expect(createBody).not.toBeNull());

    expect((createBody as Record<string, unknown>).subject).toEqual({
      type: "api-key",
      value: "c629572a-b643-4301-90fe-4572b00d007e",
    });
  });
});

import { describe, it, expect, vi, beforeEach } from "vitest";
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server, setTags } from "@/tests/msw";
import RuleModal from "../RuleModal";
import type { FirewallRulesResponse } from "@/client";
import { createTestWrapper } from "@/tests/wrapper";
import { mockFirewallRule, mockTag } from "@/tests/factories";

vi.mock("@/components/common/Modal", async () => ({
  default: (await import("@/tests/mocks")).MockModal,
}));

function renderModal(
  props: Partial<{
    open: boolean;
    editRule: FirewallRulesResponse | null;
    onClose: () => void;
  }> = {},
) {
  const merged = {
    open: true,
    editRule: null,
    onClose: vi.fn(),
    ...props,
  };
  return render(<RuleModal {...merged} />, {
    wrapper: createTestWrapper(),
  });
}

async function typePriority(
  user: ReturnType<typeof userEvent.setup>,
  value: string,
) {
  const input = screen.getByLabelText(/priority/i);
  await user.clear(input);
  if (value) await user.type(input, value);
}

function getConfirmButton() {
  return screen.getByRole("button", { name: /create rule|save changes/i });
}

beforeEach(() => {
  vi.clearAllMocks();
  server.use(
    http.post("*/api/firewall/rules", () =>
      HttpResponse.json(mockFirewallRule()),
    ),
    http.put(
      "*/api/firewall/rules/:id",
      () => new HttpResponse(null, { status: 204 }),
    ),
  );
  setTags(["production", "staging", "dev"]);
});

describe("RuleModal — create mode", () => {
  it("tells the user lower priority values are evaluated first", () => {
    renderModal();

    expect(screen.getByLabelText(/priority/i)).toHaveAccessibleDescription(
      /^Lower values are evaluated first\./,
    );
  });

  it("submit is disabled until a valid priority is entered", async () => {
    const user = userEvent.setup();
    renderModal();

    expect(getConfirmButton()).toBeDisabled();

    await typePriority(user, "100");

    await waitFor(() => expect(getConfirmButton()).not.toBeDisabled());
  });

  it("keeps submit disabled when source-IP regexp is invalid", async () => {
    const user = userEvent.setup();
    renderModal();

    await typePriority(user, "50");

    const sourceIpGroup = screen.getByRole("radiogroup", {
      name: /source ip/i,
    });
    await user.click(
      within(sourceIpGroup).getByRole("radio", {
        name: /restrict with regexp/i,
      }),
    );

    const ipInput = await screen.findByPlaceholderText(/192/i);
    fireEvent.change(ipInput, { target: { value: "[invalid(" } });

    await waitFor(() => expect(getConfirmButton()).toBeDisabled());
  });

  it("keeps submit disabled when tags mode has no tag selected", async () => {
    const user = userEvent.setup();
    renderModal();

    await typePriority(user, "50");
    await user.click(screen.getByRole("radio", { name: /filter by tags/i }));

    await waitFor(() => expect(getConfirmButton()).toBeDisabled());
  });

  it("caps tag selection at 16, ignoring a 17th tag and keeping submit enabled", async () => {
    const user = userEvent.setup();
    const names = Array.from({ length: 17 }, (_, i) => `t${i}`);
    setTags(names);

    renderModal();

    await typePriority(user, "50");
    await user.click(screen.getByRole("radio", { name: /filter by tags/i }));

    const tagInput = screen.getByPlaceholderText("Search tags...");
    await user.click(tagInput);
    await user.click(await screen.findByRole("option", { name: names[0] }));
    for (const name of names.slice(1)) {
      await user.click(screen.getByRole("option", { name }));
    }

    expect(screen.getAllByRole("button", { name: /remove tag/i })).toHaveLength(
      16,
    );
    await waitFor(() => expect(getConfirmButton()).not.toBeDisabled());
  });

  it("calls the create endpoint and closes on success", async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    renderModal({ onClose });

    await typePriority(user, "42");
    await user.click(getConfirmButton());

    await waitFor(() => expect(onClose).toHaveBeenCalled());
  });
});

describe("RuleModal — edit mode", () => {
  it("prefills all fields from editRule", async () => {
    const rule = mockFirewallRule({
      priority: 99,
      action: "deny",
      active: false,
      source_ip: "10\\.0\\..*",
      username: "admin",
      filter: { hostname: "web-.*", tags: [] },
    });
    renderModal({ editRule: rule });

    expect(screen.getByLabelText(/priority/i)).toHaveValue("99");
    expect(screen.getByRole("radio", { name: /deny/i })).toBeChecked();
    expect(screen.getByRole("switch", { name: /status/i })).toHaveAttribute(
      "aria-checked",
      "false",
    );
    expect(await screen.findByPlaceholderText(/192/i)).toHaveValue(
      "10\\.0\\..*",
    );
    expect(screen.getByPlaceholderText(/e\.g\. root/i)).toHaveValue("admin");
    expect(screen.getByPlaceholderText(/e\.g\. web-/i)).toHaveValue("web-.*");
  });

  it("calls the update endpoint and closes on save", async () => {
    const user = userEvent.setup();
    const rule = mockFirewallRule({ priority: 10, action: "deny" });
    const onClose = vi.fn();
    renderModal({ editRule: rule, onClose });

    await user.click(getConfirmButton());

    await waitFor(() => expect(onClose).toHaveBeenCalled());
  });

  it("prefills a legacy priority '0' rule but blocks submit until it is positive", async () => {
    const user = userEvent.setup();
    const rule = mockFirewallRule({ priority: 0 });
    const onClose = vi.fn();
    renderModal({ editRule: rule, onClose });

    expect(screen.getByLabelText(/priority/i)).toHaveValue("0");
    await waitFor(() => expect(getConfirmButton()).toBeDisabled());

    await typePriority(user, "5");
    await user.click(getConfirmButton());

    await waitFor(() => expect(onClose).toHaveBeenCalled());
  });
});

describe("RuleModal — tag values", () => {
  it("sends a tag with the value typed for it", async () => {
    const user = userEvent.setup();
    let body: unknown;
    server.use(
      http.post("*/api/firewall/rules", async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(mockFirewallRule());
      }),
    );
    setTags(["site", "production"]);
    const onClose = vi.fn();
    renderModal({ onClose });

    await typePriority(user, "50");
    await user.click(screen.getByRole("radio", { name: /filter by tags/i }));
    await user.click(screen.getByPlaceholderText("Search tags..."));
    await user.click(await screen.findByRole("option", { name: "site" }));
    await user.click(screen.getByRole("option", { name: "production" }));
    expect(screen.queryByLabelText("site =")).not.toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: "Match a value of site" }),
    );
    expect(screen.getByLabelText("site =")).toHaveFocus();
    await user.keyboard("lisbon");
    await user.click(getConfirmButton());

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(body).toMatchObject({
      filter: { tags: ["site=lisbon", "production"] },
    });
  });

  it("starts from the value a rule selects, and keeps it on save", async () => {
    const user = userEvent.setup();
    let body: unknown;
    server.use(
      http.put("*/api/firewall/rules/:id", async ({ request }) => {
        body = await request.json();
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const rule = mockFirewallRule({
      filter: { tags: [mockTag({ name: "site", value: "lisbon" })] },
    });
    const onClose = vi.fn();
    renderModal({ editRule: rule, onClose });

    expect(await screen.findByLabelText("site =")).toHaveValue("lisbon");
    await user.click(getConfirmButton());

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(body).toMatchObject({ filter: { tags: ["site=lisbon"] } });
  });

  it("selects any value once the value is cleared", async () => {
    const user = userEvent.setup();
    let body: unknown;
    server.use(
      http.put("*/api/firewall/rules/:id", async ({ request }) => {
        body = await request.json();
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const rule = mockFirewallRule({
      filter: { tags: [mockTag({ name: "site", value: "lisbon" })] },
    });
    const onClose = vi.fn();
    renderModal({ editRule: rule, onClose });

    await user.clear(await screen.findByLabelText("site ="));
    await user.click(getConfirmButton());

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(body).toMatchObject({ filter: { tags: ["site"] } });
  });

  it("goes back to any value from the value's close button", async () => {
    const user = userEvent.setup();
    let body: unknown;
    server.use(
      http.put("*/api/firewall/rules/:id", async ({ request }) => {
        body = await request.json();
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const rule = mockFirewallRule({
      filter: { tags: [mockTag({ name: "site", value: "lisbon" })] },
    });
    const onClose = vi.fn();
    renderModal({ editRule: rule, onClose });

    await user.click(
      await screen.findByRole("button", { name: "Match any value of site" }),
    );

    expect(screen.queryByLabelText("site =")).not.toBeInTheDocument();
    await user.click(getConfirmButton());
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(body).toMatchObject({ filter: { tags: ["site"] } });
  });
});

describe("RuleModal — API rejection", () => {
  it("names the patterns when the server refuses the rule as invalid", async () => {
    server.use(
      http.post("*/api/firewall/rules", () =>
        HttpResponse.json({ message: "invalid entity" }, { status: 400 }),
      ),
    );
    const user = userEvent.setup();
    renderModal();

    await typePriority(user, "1");
    await user.click(getConfirmButton());

    expect(
      await screen.findByText(/a pattern isn't valid/i),
    ).toBeInTheDocument();
  });

  it("shows root error alert and does not call onClose when API rejects", async () => {
    server.use(
      http.post("*/api/firewall/rules", () =>
        HttpResponse.json({ message: "Server error" }, { status: 500 }),
      ),
    );
    const user = userEvent.setup();
    const onClose = vi.fn();
    renderModal({ onClose });

    await typePriority(user, "1");
    await user.click(getConfirmButton());

    await waitFor(() =>
      expect(screen.getByText(/failed to create rule/i)).toBeInTheDocument(),
    );
    expect(onClose).not.toHaveBeenCalled();
  });
});

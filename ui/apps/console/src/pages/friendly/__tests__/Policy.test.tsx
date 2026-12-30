import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { Route, Routes } from "react-router-dom";
import { beforeEach, describe, expect, it } from "vitest";
import type { AccessPolicy } from "@/client";
import { mockAccessPolicy, mockTag } from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import Policy from "../Policy";

let sent: { method: string; body: unknown } | null = null;

function serve(...policies: AccessPolicy[]) {
  server.use(
    http.get("*/api/access-policies", () => HttpResponse.json(policies)),
  );
}

beforeEach(() => {
  sent = null;
  seedAuthStore();
  server.use(
    http.get("*/api/namespaces/api-key", () => HttpResponse.json([])),
    http.get("*/api/tags", () =>
      jsonWithTotal(["web", "db", "eu", "us"].map((name) => mockTag({ name }))),
    ),
    ...defaultHandlers,
    http.post("*/api/access-policies", async ({ request }) => {
      sent = { method: "POST", body: await request.json() };
      return HttpResponse.json(mockAccessPolicy());
    }),
    http.put("*/api/access-policies/:id", async ({ request }) => {
      sent = { method: "PUT", body: await request.json() };
      return HttpResponse.json(mockAccessPolicy());
    }),
  );
});

function renderPage(path: string) {
  return render(
    <Routes>
      <Route path="/access-policies" element={<p>the list</p>} />
      <Route path="/access-policies/new" element={<Policy />} />
      <Route path="/access-policies/:id" element={<Policy />} />
    </Routes>,
    { wrapper: createTestWrapper({ initialEntries: [path] }) },
  );
}

const question = (name: string) =>
  screen.findByRole("group", { name }).then(within);

async function pick(group: string, choice: string | RegExp) {
  const user = userEvent.setup();
  await user.click(
    (await question(group)).getByRole("button", { name: choice }),
  );
}

describe("Policy", () => {
  it("retells the policy after every choice", async () => {
    serve();
    renderPage("/access-policies/new");

    expect(
      await screen.findByText(
        (_, element) =>
          element?.tagName === "P" &&
          element.textContent ===
            "Everyone in the namespace can log in to every device as any user",
      ),
    ).toBeInTheDocument();

    await pick("Allow or block?", "Block");
    await pick("Who?", "A role");
    await pick("Who?", /operator/);

    expect(
      screen.getByText(
        (_, element) =>
          element?.tagName === "P" &&
          element.textContent ===
            "Nobody with the operator role can log in to any device as any user",
      ),
    ).toBeInTheDocument();
  });

  it("creates what was chosen and goes back to the list", async () => {
    const user = userEvent.setup();
    serve();
    renderPage("/access-policies/new");

    await pick("On which devices?", "The ones with a tag");
    await pick("On which devices?", "web");
    await pick("Confirm who they are?", "Every hour");
    const save = screen.getByRole("button", { name: "Create policy" });
    expect(save).toBeDisabled();
    await user.type(screen.getByLabelText("Name"), "Web");
    await user.click(save);

    expect(await screen.findByText("the list")).toBeInTheDocument();
    expect(sent).toEqual({
      method: "POST",
      body: {
        name: "Web",
        action: "allow",
        subject: { type: "all-members", value: "" },
        filter: { tags: ["web"] },
        logins: ["*"],
        source_ip: [],
        require_reauth: true,
        reauth_period: 3600,
      },
    });
  });

  it("stops at three tags", async () => {
    serve();
    renderPage("/access-policies/new");

    await pick("On which devices?", "The ones with a tag");
    for (const tag of ["web", "db", "eu"]) await pick("On which devices?", tag);

    expect(
      (await question("On which devices?")).getByRole("button", { name: "us" }),
    ).toBeDisabled();
  });

  it("edits the policy the URL names and lists only the others", async () => {
    const user = userEvent.setup();
    serve(
      mockAccessPolicy({ id: "p1", name: "Mine" }),
      mockAccessPolicy({ id: "p2", name: "Another" }),
    );
    renderPage("/access-policies/p1");

    const others = await screen.findByRole("complementary", {
      name: "Already in place",
    });
    expect(within(others).getByText("Another")).toBeInTheDocument();
    expect(within(others).queryByText("Mine")).not.toBeInTheDocument();

    await user.type(screen.getByLabelText("Name"), " too");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    await waitFor(() =>
      expect(sent).toMatchObject({
        method: "PUT",
        body: { name: "Mine too", logins: ["root"] },
      }),
    );
  });

  it("says when the policy is gone", async () => {
    serve();
    renderPage("/access-policies/gone");
    expect(await screen.findByText(/policy not found/i)).toBeInTheDocument();
  });
});

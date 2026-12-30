import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import NameNamespace from "../NameNamespace";

describe("NameNamespace", () => {
  it("suggests the username, fits what is typed to a valid name and says when it is taken", async () => {
    const user = userEvent.setup();
    let sent: unknown = null;
    seedAuthStore({ user: "Ana.Souza" });
    server.use(
      http.post("*/api/namespaces", async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json({}, { status: 409 });
      }),
    );
    render(<NameNamespace />, {
      wrapper: createTestWrapper({ initialEntries: ["/dashboard"] }),
    });

    const field = screen.getByRole("textbox");
    expect(field).toHaveValue("ana-souza");
    await user.clear(field);
    await user.type(field, "Minha Oficina{Enter}");

    await waitFor(() => expect(sent).toMatchObject({ name: "minha-oficina" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "A namespace with this name already exists.",
    );
  });
});

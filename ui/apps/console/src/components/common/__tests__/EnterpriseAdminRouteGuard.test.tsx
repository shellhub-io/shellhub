import { render, screen } from "@testing-library/react";
import { MemoryRouter, Routes, Route } from "react-router-dom";
import { describe, it, expect } from "vitest";
import { CurrentUrl } from "@/tests/CurrentUrl";
import { setEdition } from "@/tests/edition";
import { ADMIN_INSTANCE_PATH } from "@/utils/adminRoute";
import EnterpriseAdminRouteGuard from "../EnterpriseAdminRouteGuard";

function renderRoute() {
  return render(
    <MemoryRouter initialEntries={["/admin/enterprise-page"]}>
      <Routes>
        <Route element={<EnterpriseAdminRouteGuard />}>
          <Route
            path="/admin/enterprise-page"
            element={<h1>Enterprise page</h1>}
          />
        </Route>
        <Route path={ADMIN_INSTANCE_PATH} element={<CurrentUrl />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("EnterpriseAdminRouteGuard", () => {
  it("redirects to the instance overview on cloud", () => {
    setEdition("cloud");

    renderRoute();

    expect(screen.getByRole("status", { name: "URL" })).toHaveTextContent(
      ADMIN_INSTANCE_PATH,
    );
    expect(
      screen.queryByRole("heading", { name: "Enterprise page" }),
    ).not.toBeInTheDocument();
  });

  it("renders the page on enterprise", () => {
    setEdition("enterprise");

    renderRoute();

    expect(
      screen.getByRole("heading", { name: "Enterprise page" }),
    ).toBeInTheDocument();
  });
});

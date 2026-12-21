import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import React from "react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";

vi.mock("../BillingPayment", () => ({
  default: ({
    onHasDefault,
    onNoPaymentMethods,
  }: {
    onHasDefault: () => void;
    onNoPaymentMethods: () => void;
  }) =>
    React.createElement(
      "section",
      { "aria-label": "Billing payment" },
      React.createElement(
        "button",
        {
          type: "button",
          onClick: onHasDefault,
        },
        "Set default",
      ),
      React.createElement(
        "button",
        {
          type: "button",
          onClick: onNoPaymentMethods,
        },
        "Clear default",
      ),
    ),
}));

vi.mock("../BillingLetter", () => ({
  default: () =>
    React.createElement("section", { "aria-label": "Billing letter" }),
}));

vi.mock("../BillingCheckout", () => ({
  default: () =>
    React.createElement("section", { "aria-label": "Billing checkout" }),
}));

vi.mock("../BillingSuccessful", () => ({
  default: () =>
    React.createElement("section", { "aria-label": "Billing successful" }),
}));

vi.mock("@/components/common/BaseDialog", async () => ({
  default: (await import("@/tests/mocks")).MockBaseDialog,
}));

import BillingDialog from "../BillingDialog";

beforeEach(() => {
  vi.clearAllMocks();
  seedAuthStore();
  server.use(
    http.post(
      "*/api/billing/subscription",
      () => new HttpResponse(null, { status: 204 }),
    ),
    http.get("*/api/billing/subscription", () =>
      HttpResponse.json({ status: "active" }),
    ),
  );
});

function renderDialog(onClose = vi.fn(), onSuccess = vi.fn()) {
  return {
    onClose,
    onSuccess,
    ...render(
      <BillingDialog open={true} onClose={onClose} onSuccess={onSuccess} />,
      { wrapper: createTestWrapper() },
    ),
  };
}

async function goToStep2(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: /next/i }));
}

async function goToStep3(user: ReturnType<typeof userEvent.setup>) {
  await goToStep2(user);
  await user.click(screen.getByRole("button", { name: "Set default" }));
  await user.click(screen.getByRole("button", { name: /^next$/i }));
}

describe("BillingDialog", () => {
  describe("Step 1 — Overview", () => {
    it("clicking 'Next' advances to step 2 (BillingPayment)", async () => {
      const user = userEvent.setup();
      renderDialog();
      expect(screen.getByRole("status")).toHaveTextContent(
        /step 1 of 4.*overview/i,
      );

      await goToStep2(user);

      expect(
        screen.getByRole("region", { name: "Billing payment" }),
      ).toBeInTheDocument();
    });
  });

  describe("Step 2 — Payment method", () => {
    it("'Next' button is disabled until onHasDefault fires", async () => {
      const user = userEvent.setup();
      renderDialog();
      await goToStep2(user);
      expect(screen.getByRole("button", { name: /^next$/i })).toBeDisabled();
    });

    it("'Next' button is enabled after onHasDefault fires", async () => {
      const user = userEvent.setup();
      renderDialog();
      await goToStep2(user);
      await user.click(screen.getByRole("button", { name: "Set default" }));
      expect(
        screen.getByRole("button", { name: /^next$/i }),
      ).not.toBeDisabled();
    });

    it("'Next' becomes disabled again when onNoPaymentMethods fires", async () => {
      const user = userEvent.setup();
      renderDialog();
      await goToStep2(user);
      await user.click(screen.getByRole("button", { name: "Set default" }));
      await user.click(screen.getByRole("button", { name: "Clear default" }));
      expect(screen.getByRole("button", { name: /^next$/i })).toBeDisabled();
    });

    it("clicking 'Next' after onHasDefault advances to step 3 (BillingCheckout)", async () => {
      const user = userEvent.setup();
      renderDialog();

      await goToStep2(user);
      expect(screen.getByRole("status")).toHaveTextContent(
        /step 2 of 4.*payment method/i,
      );

      await user.click(screen.getByRole("button", { name: "Set default" }));
      await user.click(screen.getByRole("button", { name: /^next$/i }));

      expect(
        screen.getByRole("region", { name: "Billing checkout" }),
      ).toBeInTheDocument();
      expect(screen.getByRole("status")).toHaveTextContent(
        /step 3 of 4.*review/i,
      );
    });
  });

  describe("Step 3 — Review", () => {
    it("advances to step 4 after subscription is active", async () => {
      const user = userEvent.setup();
      renderDialog();
      await goToStep3(user);
      await user.click(
        screen.getByRole("button", { name: /confirm subscription/i }),
      );
      expect(
        await screen.findByRole("region", { name: "Billing successful" }),
      ).toBeInTheDocument();
    });

    it("advances to step 4 when subscription status is 'trialing'", async () => {
      server.use(
        http.get("*/api/billing/subscription", () =>
          HttpResponse.json({ status: "trialing" }),
        ),
      );
      const user = userEvent.setup();
      renderDialog();
      await goToStep3(user);
      await user.click(
        screen.getByRole("button", { name: /confirm subscription/i }),
      );
      expect(
        await screen.findByRole("region", { name: "Billing successful" }),
      ).toBeInTheDocument();
    });

    it("shows error and stays on step 3 when status is 'incomplete'", async () => {
      server.use(
        http.get("*/api/billing/subscription", () =>
          HttpResponse.json({ status: "incomplete" }),
        ),
      );
      const user = userEvent.setup();
      renderDialog();
      await goToStep3(user);
      await user.click(
        screen.getByRole("button", { name: /confirm subscription/i }),
      );
      await waitFor(() =>
        expect(screen.getByRole("alert")).toHaveTextContent(
          /additional confirmation/i,
        ),
      );
      expect(
        screen.getByRole("region", { name: "Billing checkout" }),
      ).toBeInTheDocument();
    });

    it("shows 'wasn't fully activated' error for non-active non-incomplete statuses", async () => {
      server.use(
        http.get("*/api/billing/subscription", () =>
          HttpResponse.json({ status: "past_due" }),
        ),
      );
      const user = userEvent.setup();
      renderDialog();
      await goToStep3(user);
      await user.click(
        screen.getByRole("button", { name: /confirm subscription/i }),
      );
      await waitFor(() =>
        expect(screen.getByRole("alert")).toHaveTextContent(
          /wasn't fully activated/i,
        ),
      );
    });

    it("shows 'unpaid invoices' error on 402 response", async () => {
      server.use(
        http.post("*/api/billing/subscription", () =>
          HttpResponse.json({}, { status: 402 }),
        ),
      );
      const user = userEvent.setup();
      renderDialog();
      await goToStep3(user);
      await user.click(
        screen.getByRole("button", { name: /confirm subscription/i }),
      );
      await waitFor(() =>
        expect(screen.getByRole("alert")).toHaveTextContent(/unpaid invoices/i),
      );
    });

    it("shows generic error on non-402 failure", async () => {
      server.use(
        http.post("*/api/billing/subscription", () =>
          HttpResponse.json({}, { status: 500 }),
        ),
      );
      const user = userEvent.setup();
      renderDialog();
      await goToStep3(user);
      await user.click(
        screen.getByRole("button", { name: /confirm subscription/i }),
      );
      await waitFor(() =>
        expect(screen.getByRole("alert")).toHaveTextContent(
          /couldn't complete your subscription/i,
        ),
      );
    });

    it("disables 'Confirm subscription' and shows 'Subscribing…' while pending", async () => {
      server.use(
        http.post("*/api/billing/subscription", () => new Promise(() => {})),
      );
      const user = userEvent.setup();
      renderDialog();
      await goToStep3(user);
      await user.click(
        screen.getByRole("button", { name: /confirm subscription/i }),
      );
      await waitFor(() =>
        expect(
          screen.getByRole("button", { name: /subscribing/i }),
        ).toBeDisabled(),
      );
    });
  });

  describe("Step 4 — Success", () => {
    async function goToStep4(user: ReturnType<typeof userEvent.setup>) {
      await goToStep3(user);
      await user.click(
        screen.getByRole("button", { name: /confirm subscription/i }),
      );
      expect(
        await screen.findByRole("region", { name: "Billing successful" }),
      ).toBeInTheDocument();
    }

    it("clicking 'Done' calls onSuccess and onClose", async () => {
      const user = userEvent.setup();
      const { onClose, onSuccess } = renderDialog();
      await goToStep4(user);
      expect(screen.getByRole("status")).toHaveTextContent(
        /step 4 of 4.*success/i,
      );

      await user.click(screen.getByRole("button", { name: /done/i }));

      expect(onSuccess).toHaveBeenCalledOnce();
      expect(onClose).toHaveBeenCalledOnce();
    });
  });

  describe("Navigation — Back button", () => {
    it("'Back' on step 2 returns to step 1", async () => {
      const user = userEvent.setup();
      renderDialog();
      await goToStep2(user);
      await user.click(screen.getByRole("button", { name: /back/i }));
      expect(
        screen.getByRole("region", { name: "Billing letter" }),
      ).toBeInTheDocument();
    });

    it("'Back' on step 3 returns to step 2", async () => {
      const user = userEvent.setup();
      renderDialog();
      await goToStep3(user);
      await user.click(screen.getByRole("button", { name: /back/i }));
      expect(
        screen.getByRole("region", { name: "Billing payment" }),
      ).toBeInTheDocument();
    });

    it("'Back' clears any existing error message", async () => {
      server.use(
        http.get("*/api/billing/subscription", () =>
          HttpResponse.json({ status: "past_due" }),
        ),
      );
      const user = userEvent.setup();
      renderDialog();
      await goToStep3(user);
      await user.click(
        screen.getByRole("button", { name: /confirm subscription/i }),
      );
      expect(await screen.findByRole("alert")).toBeInTheDocument();
      await user.click(screen.getByRole("button", { name: /back/i }));
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    });
  });

  describe("Close / X button", () => {
    it("clicking 'Close' in the footer calls onClose on step 1", async () => {
      const user = userEvent.setup();
      const { onClose } = renderDialog();
      await user.click(screen.getByRole("button", { name: /^close$/i }));
      expect(onClose).toHaveBeenCalledOnce();
    });
  });
});

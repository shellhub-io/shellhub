import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, it, expect, vi, beforeEach } from "vitest";
import type { Customer } from "@/client";
import {
  mockCustomer,
  mockNamespace,
  mockPaymentMethod,
} from "@/tests/factories";
import { server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import BillingDialog from "../BillingDialog";

let customer: Customer;

function setDefaultCard(isDefault: boolean) {
  customer = mockCustomer({
    payment_methods: [mockPaymentMethod({ default: isDefault })],
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  seedAuthStore();
  setDefaultCard(false);
  server.use(
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(
        mockNamespace({
          billing: {
            customer_id: "cus_123",
            created_at: "2024-01-01T00:00:00Z",
            updated_at: "2024-01-01T00:00:00Z",
          },
        }),
      ),
    ),
    http.get("*/api/billing/customer", () => HttpResponse.json(customer)),
    http.post("*/api/billing/paymentmethod/default", () => {
      setDefaultCard(true);
      return new HttpResponse(null, { status: 204 });
    }),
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

function heading(name: string) {
  return screen.findByRole("heading", { name });
}

function nextButton() {
  return screen.getByRole("button", { name: /^next$/i });
}

async function chooseDefaultCard(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    screen.getByRole("button", { name: "Set visa ending 4242 as default" }),
  );
  await waitFor(() => expect(nextButton()).toBeEnabled());
}

async function goToStep2(user: ReturnType<typeof userEvent.setup>) {
  await user.click(nextButton());
  await heading("Payment method");
}

async function goToStep3(user: ReturnType<typeof userEvent.setup>) {
  await goToStep2(user);
  await chooseDefaultCard(user);
  await user.click(nextButton());
  await heading("Review and confirm");
}

describe("BillingDialog", () => {
  describe("Step 1 — Overview", () => {
    it("clicking 'Next' advances to the payment method", async () => {
      const user = userEvent.setup();
      renderDialog();
      expect(screen.getByRole("status")).toHaveTextContent(
        /step 1 of 4.*overview/i,
      );

      await goToStep2(user);

      expect(screen.getByRole("status")).toHaveTextContent(
        /step 2 of 4.*payment method/i,
      );
    });
  });

  describe("Step 2 — Payment method", () => {
    it("keeps 'Next' disabled until a card is the default", async () => {
      const user = userEvent.setup();
      renderDialog();
      await goToStep2(user);
      expect(nextButton()).toBeDisabled();

      await chooseDefaultCard(user);

      expect(nextButton()).toBeEnabled();
    });

    it("disables 'Next' again when the default card is gone on return", async () => {
      const user = userEvent.setup();
      renderDialog();
      await goToStep2(user);
      await chooseDefaultCard(user);
      await user.click(screen.getByRole("button", { name: /back/i }));
      await heading("Premium subscription");

      setDefaultCard(false);
      await goToStep2(user);

      await waitFor(() => expect(nextButton()).toBeDisabled());
    });

    it("clicking 'Next' with a default card advances to the review", async () => {
      const user = userEvent.setup();
      renderDialog();

      await goToStep3(user);

      expect(screen.getByRole("status")).toHaveTextContent(
        /step 3 of 4.*review/i,
      );
      expect(screen.getByText("Visa • 4242")).toBeInTheDocument();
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
      expect(await heading("Subscription activated")).toBeInTheDocument();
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
      expect(await heading("Subscription activated")).toBeInTheDocument();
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
      expect(await heading("Review and confirm")).toBeInTheDocument();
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
      expect(await heading("Subscription activated")).toBeInTheDocument();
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
      expect(await heading("Premium subscription")).toBeInTheDocument();
    });

    it("'Back' on step 3 returns to step 2", async () => {
      const user = userEvent.setup();
      renderDialog();
      await goToStep3(user);
      await user.click(screen.getByRole("button", { name: /back/i }));
      expect(await heading("Payment method")).toBeInTheDocument();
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

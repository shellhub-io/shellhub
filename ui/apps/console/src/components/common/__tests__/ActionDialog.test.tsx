import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, it, expect, vi, beforeEach } from "vitest";
import type { SdkHttpError } from "@/api/errors";
import type { Action } from "@/hooks/useActionDialog";
import { useAuthStore } from "@/stores/authStore";
import { setEdition } from "@/tests/edition";
import { mockDevice } from "@/tests/factories";
import { jsonWithTotal, server } from "@/tests/msw";
import { clickOnceEnabled, noReplacedDevice } from "@/tests/replacement";
import { createTestWrapper } from "@/tests/wrapper";
import ActionDialog from "../ActionDialog";

function makeSdkError(status: number): Error & SdkHttpError {
  return Object.assign(new Error("Request failed"), {
    status,
    headers: new Headers(),
  });
}

vi.mock("../ConfirmDialog", async () => ({
  default: (await import("@/tests/mocks")).MockConfirmDialog,
}));

vi.mock("../BaseDialog", async () => ({
  default: (await import("@/tests/mocks")).MockBaseDialog,
}));

const mockNavigate = vi.fn();
vi.mock("react-router-dom", async () => {
  const actual =
    await vi.importActual<typeof import("react-router-dom")>(
      "react-router-dom",
    );
  return { ...actual, useNavigate: () => mockNavigate };
});

const entity = { uid: "uid-1", name: "my-device" };
const acceptAction: Action = { entity, operation: "accept" };
const rejectAction: Action = { entity, operation: "reject" };
const removeAction: Action = { entity, operation: "remove" };

function renderDialog(
  overrides: Partial<{
    action: Action;
    entityType: "device" | "container";
    runAction: (...args: unknown[]) => Promise<void>;
    onClose: () => void;
    onSuccess: () => void;
  }> = {},
) {
  const props = {
    action: acceptAction,
    entityType: "device" as const,
    runAction: vi.fn<() => Promise<void>>().mockResolvedValue(undefined),
    onClose: vi.fn(),
    onSuccess: vi.fn(),
    ...overrides,
  };
  const Wrapper = createTestWrapper({ initialEntries: ["/"] });
  render(
    <Wrapper>
      <ActionDialog {...props} />
    </Wrapper>,
  );
  return props;
}

beforeEach(() => {
  vi.clearAllMocks();
  setEdition("community");
  useAuthStore.setState({ role: "owner" });
  server.use(
    http.get("*/api/devices/uid-1", () =>
      HttpResponse.json(mockDevice({ uid: "uid-1", status: "pending" })),
    ),
    ...noReplacedDevice,
  );
});

describe("ActionDialog", () => {
  describe("title and confirm label", () => {
    it.each([
      [acceptAction, "device", "Accept device", "Accept device"],
      [rejectAction, "device", "Reject device", "Reject device"],
      [removeAction, "device", "Remove device", "Remove device"],
      [acceptAction, "container", "Accept container", "Accept container"],
    ] as const)(
      "renders '%s' as '%s' with a '%s' button",
      (action, entityType, title, confirmLabel) => {
        renderDialog({ action, entityType });
        expect(
          screen.getByRole("heading", { name: title }),
        ).toBeInTheDocument();
        expect(
          screen.getByRole("button", { name: confirmLabel }),
        ).toBeInTheDocument();
      },
    );
  });

  describe("accepting a device that replaces an offline one", () => {
    function withSameIdentityDevice({ online }: { online: boolean }) {
      server.use(
        http.get("*/api/devices/uid-1", () =>
          HttpResponse.json(
            mockDevice({
              uid: "uid-1",
              name: "my-device",
              status: "pending",
              identity: { mac: "aa:bb:cc:dd:ee:ff" },
            }),
          ),
        ),
        http.get("*/api/devices", () =>
          jsonWithTotal([
            mockDevice({
              uid: "uid-old",
              name: "field-box",
              status: "accepted",
              online,
              identity: { mac: "aa:bb:cc:dd:ee:ff" },
            }),
          ]),
        ),
      );
    }

    function replaceRefusal(name: string): Error & SdkHttpError {
      return Object.assign(makeSdkError(409), {
        message:
          "accepting the device replaces an offline device with the same identity and deletes its record",
        fields: { replace: name },
      });
    }

    it("asks to confirm the replacement the server names when the lookup found none", async () => {
      const user = userEvent.setup();
      const runAction = vi
        .fn()
        .mockRejectedValueOnce(replaceRefusal("field-box"))
        .mockResolvedValueOnce(undefined);
      const props = renderDialog({ runAction });

      await clickOnceEnabled(user, "Accept device");

      expect(screen.getByRole("dialog")).toHaveTextContent(
        /field-box is offline and shares its identity or device key/,
      );
      await user.click(
        screen.getByRole("button", { name: "Replace field-box" }),
      );

      expect(runAction).toHaveBeenLastCalledWith(
        acceptAction.entity,
        "accept",
        true,
      );
      expect(props.onSuccess).toHaveBeenCalledWith("accept");
    });

    it("tells a member who cannot remove devices why the server refused a replacement it found", async () => {
      const user = userEvent.setup();
      useAuthStore.setState({ role: "operator" });
      const runAction = vi.fn().mockRejectedValueOnce(
        Object.assign(makeSdkError(403), {
          message:
            "accepting the device replaces an offline device with the same identity, which needs permission to remove devices",
        }),
      );
      renderDialog({ runAction });

      await clickOnceEnabled(user, "Accept device");

      expect(screen.getByRole("dialog")).toHaveTextContent(
        /only a member allowed to remove devices/,
      );
      expect(
        screen.queryByRole("button", { name: /^Replace/ }),
      ).not.toBeInTheDocument();
    });

    it("names the device it replaces before the confirmation", async () => {
      withSameIdentityDevice({ online: false });
      renderDialog();

      expect(
        await screen.findByRole("button", { name: "Replace field-box" }),
      ).toBeEnabled();
      expect(screen.getByRole("dialog")).toHaveTextContent(
        /field-box is offline and reports the same identity/,
      );
    });

    it("confirms the replacement to the action it runs", async () => {
      const user = userEvent.setup();
      withSameIdentityDevice({ online: false });
      const runAction = vi.fn().mockResolvedValue(undefined);
      renderDialog({ runAction });

      await user.click(
        await screen.findByRole("button", { name: "Replace field-box" }),
      );

      expect(runAction).toHaveBeenCalledWith(
        acceptAction.entity,
        "accept",
        true,
      );
    });

    it("refuses to confirm when it cannot check for a device the accept replaces", async () => {
      withSameIdentityDevice({ online: false });
      server.use(
        http.get("*/api/devices", () =>
          HttpResponse.json({ message: "boom" }, { status: 500 }),
        ),
      );
      renderDialog();

      expect(
        await screen.findByText(/could not check whether accepting replaces/i),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: "Accept device" }),
      ).toBeDisabled();
    });

    it("names an offline container with the same identity that a container accept replaces", async () => {
      server.use(
        http.get("*/api/containers", () =>
          jsonWithTotal([
            mockDevice({
              uid: "uid-old-container",
              name: "old-container",
              status: "accepted",
              online: false,
              identity: { mac: "aa:bb:cc:dd:ee:ff" },
            }),
          ]),
        ),
      );
      server.use(
        http.get("*/api/devices/uid-1", () =>
          HttpResponse.json(
            mockDevice({
              uid: "uid-1",
              status: "pending",
              identity: { mac: "aa:bb:cc:dd:ee:ff" },
            }),
          ),
        ),
      );
      renderDialog({ entityType: "container" });

      expect(
        await screen.findByRole("button", { name: "Replace old-container" }),
      ).toBeEnabled();
    });

    it("does not let a member who cannot remove devices confirm it", async () => {
      useAuthStore.setState({ role: "operator" });
      withSameIdentityDevice({ online: false });
      renderDialog();

      expect(
        await screen.findByRole("button", { name: "Replace field-box" }),
      ).toBeDisabled();
      expect(screen.getByRole("dialog")).toHaveTextContent(
        /only a member allowed to remove devices/,
      );
    });

    it("names an offline device that reports the same empty identity", async () => {
      server.use(
        http.get("*/api/devices/uid-1", () =>
          HttpResponse.json(
            mockDevice({
              uid: "uid-1",
              status: "pending",
              identity: { mac: "" },
            }),
          ),
        ),
        http.get("*/api/devices", () =>
          jsonWithTotal([
            mockDevice({
              uid: "uid-old",
              name: "no-mac-box",
              status: "accepted",
              online: false,
              identity: { mac: "" },
            }),
          ]),
        ),
      );
      renderDialog();

      expect(
        await screen.findByRole("button", { name: "Replace no-mac-box" }),
      ).toBeEnabled();
    });

    it("refuses the accept while the device with that identity is online", async () => {
      withSameIdentityDevice({ online: true });
      renderDialog();

      expect(
        await screen.findByText(
          /field-box reports the same identity and is online/,
        ),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: "Accept device" }),
      ).toBeDisabled();
      expect(
        screen.queryByRole("button", { name: /^Replace/ }),
      ).not.toBeInTheDocument();
    });

    it("switches to the replacement once the device with that identity goes offline", async () => {
      vi.useFakeTimers({ shouldAdvanceTime: true });
      try {
        withSameIdentityDevice({ online: true });
        renderDialog();
        await screen.findByText(/is online/);

        withSameIdentityDevice({ online: false });
        await vi.advanceTimersByTimeAsync(5_000);

        expect(
          await screen.findByRole("button", { name: "Replace field-box" }),
        ).toBeEnabled();
      } finally {
        vi.useRealTimers();
      }
    });
  });

  describe("error handling — accept", () => {
    it.each([
      [402, /license/i],
      [403, /permission/i],
      [409, /already exists/i],
    ])("shows the %i message when accept fails", async (status, message) => {
      const user = userEvent.setup();
      setEdition("enterprise");
      const runAction = vi.fn().mockRejectedValue(makeSdkError(status));
      renderDialog({ runAction });
      await clickOnceEnabled(user, /^accept (device|container)$/i);
      await waitFor(() =>
        expect(screen.getByRole("alert")).toHaveTextContent(message),
      );
    });
  });

  describe("error handling — reject/remove", () => {
    it.each([
      [rejectAction, "device", "Reject device", /failed to reject device/i],
      [removeAction, "device", "Remove device", /failed to remove device/i],
      [
        removeAction,
        "container",
        "Remove container",
        /failed to remove container/i,
      ],
    ] as const)(
      "shows the generic error naming the %s and %s",
      async (action, entityType, confirmLabel, message) => {
        const user = userEvent.setup();
        const runAction = vi.fn().mockRejectedValue(makeSdkError(500));
        renderDialog({ action, entityType, runAction });
        await user.click(screen.getByRole("button", { name: confirmLabel }));
        await waitFor(() =>
          expect(screen.getByRole("alert")).toHaveTextContent(message),
        );
      },
    );
  });

  describe("billing dialog — cloud 402 on accept", () => {
    beforeEach(() => {
      setEdition("cloud");
    });

    it.each([
      ["device", "Device limit reached"],
      ["container", "Container limit reached"],
    ] as const)(
      "shows the %s billing ConfirmDialog for owners",
      async (entityType, title) => {
        const user = userEvent.setup();
        useAuthStore.setState({ role: "owner" });
        const runAction = vi.fn().mockRejectedValue(makeSdkError(402));
        renderDialog({ entityType, runAction });
        await clickOnceEnabled(user, /^accept (device|container)$/i);
        expect(await screen.findByText(title)).toBeInTheDocument();
        expect(
          screen.getByRole("button", { name: "Go to billing" }),
        ).toBeInTheDocument();
        expect(
          screen.getByRole("button", { name: "Not now" }),
        ).toBeInTheDocument();
      },
    );

    it("shows BaseDialog with single Close button for non-owners", async () => {
      const user = userEvent.setup();
      useAuthStore.setState({ role: "observer" });
      const runAction = vi.fn().mockRejectedValue(makeSdkError(402));
      renderDialog({ runAction });
      await clickOnceEnabled(user, /^accept (device|container)$/i);
      expect(
        await screen.findByText("Device limit reached"),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: /^Close$/ }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: "Go to billing" }),
      ).not.toBeInTheDocument();
    });

    it("navigates to billing on owner confirm", async () => {
      const user = userEvent.setup();
      useAuthStore.setState({ role: "owner" });
      const runAction = vi.fn().mockRejectedValue(makeSdkError(402));
      renderDialog({ runAction });
      await clickOnceEnabled(user, /^accept (device|container)$/i);
      await screen.findByText("Device limit reached");
      await user.click(screen.getByRole("button", { name: "Go to billing" }));
      expect(mockNavigate).toHaveBeenCalledWith("/settings/billing");
    });

    it("does not trigger billing dialog for reject 402", async () => {
      const user = userEvent.setup();
      const runAction = vi.fn().mockRejectedValue(makeSdkError(402));
      renderDialog({ action: rejectAction, runAction });
      await user.click(screen.getByRole("button", { name: "Reject device" }));
      expect(await screen.findByRole("alert")).toBeInTheDocument();
      expect(
        screen.queryByText("Device limit reached"),
      ).not.toBeInTheDocument();
    });
  });
});

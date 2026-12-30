import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";

async function loadStore() {
  vi.resetModules();
  return (await import("../interfaceStore")).useInterfaceStore;
}

const drawnFriendly = () =>
  document.documentElement.classList.contains("friendly");

beforeEach(() => {
  localStorage.clear();
  document.documentElement.className = "light";
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("interfaceStore", () => {
  it("starts classic when nothing was chosen", async () => {
    expect((await loadStore()).getState().current).toBe("classic");
    expect(drawnFriendly()).toBe(false);
  });

  it("keeps the friendly choice across a reload and draws it from the start", async () => {
    (await loadStore()).getState().setInterface("friendly");
    document.documentElement.className = "light";

    expect((await loadStore()).getState().current).toBe("friendly");
    expect(drawnFriendly()).toBe(true);
  });

  it("goes back to classic without touching the theme", async () => {
    const store = await loadStore();
    store.getState().setInterface("friendly");
    store.getState().setInterface("classic");

    expect(document.documentElement.className).toBe("light");
    expect((await loadStore()).getState().current).toBe("classic");
  });

  it("starts classic when the browser refuses storage", async () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("denied");
    });
    expect((await loadStore()).getState().current).toBe("classic");
  });
});

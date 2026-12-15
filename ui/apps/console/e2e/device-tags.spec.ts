import { expect } from "@playwright/test";
import { getDevice, updateDeviceStatus } from "@/client";
import { buildRequestContext } from "./api";
import { enrollDevice } from "./devices";
import { createTeam, signInAndOpen } from "./helpers";
import { test } from "./test";

test("a tag value set on the device page shows in a tag column that survives a reload", async ({
  page,
}) => {
  const team = await createTeam();
  const device = await enrollDevice(team);
  await updateDeviceStatus({
    ...buildRequestContext({ token: team.owner.token }),
    path: { uid: device.uid, status: "accept" },
  });

  await signInAndOpen(page, team.owner.username, `/devices/${device.uid}`);
  await page.getByLabel("Tag value").fill("ABC123");
  await page.getByLabel("New tag").fill("serial");
  await page.getByLabel("New tag").press("Enter");
  await expect(page.getByText("serial:")).toBeVisible();

  await page.goto("/devices");
  await page.getByRole("button", { name: /^columns/i }).click();
  const serialColumn = page.getByRole("checkbox", { name: "serial" });
  await serialColumn.press("Space");
  await expect(serialColumn).toBeChecked();
  await page.keyboard.press("Escape");

  const row = page.getByRole("row").filter({ hasText: device.name });
  await expect(row.getByRole("button", { name: "ABC123" })).toBeVisible();

  await page.reload();
  await expect(
    page.getByRole("columnheader", { name: /serial/i }),
  ).toBeVisible();
  await expect(row.getByRole("button", { name: "ABC123" })).toBeVisible();

  const { data } = await getDevice({
    ...buildRequestContext({ token: team.owner.token }),
    path: { uid: device.uid },
  });
  expect(data.tags).toContainEqual(
    expect.objectContaining({ name: "serial", value: "ABC123" }),
  );
});

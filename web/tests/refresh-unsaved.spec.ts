import { test, expect } from "@playwright/test";

test("error refresh confirms before discarding unsaved constraints", async ({ page }) => {
  await page.goto("/");
  const destination = page.getByLabel("目的地", { exact: true });
  await destination.fill("杭州");
  await page.getByRole("button", { name: "保存出行约束" }).click();
  await expect(page.locator(".saved-note")).toContainText("已保存到本机");
  await destination.fill("苏州");
  let reloads = 0;
  await page.route("**/api/sessions/*", async route => {
    if (route.request().method() === "PUT") {
      await route.fulfill({ status: 503, json: { error: "保存失败" } });
    } else {
      if (route.request().method() === "GET") reloads++;
      await route.continue();
    }
  });
  await page.getByRole("button", { name: "保存出行约束" }).click();
  await expect(page.getByRole("alert")).toContainText("保存失败");
  page.once("dialog", async dialog => {
    expect(dialog.message()).toContain("尚未保存");
    await dialog.dismiss();
  });
  await page.getByRole("button", { name: "刷新", exact: true }).click();
  await expect(destination).toHaveValue("苏州");
  await expect(page.locator(".saved-note")).toContainText("有未保存修改");
  expect(reloads).toBe(0);
  page.once("dialog", dialog => dialog.accept());
  await page.getByRole("button", { name: "刷新", exact: true }).click();
  await expect(destination).toHaveValue("杭州");
  await expect(page.locator(".saved-note")).toContainText("已保存到本机");
  await expect(page.getByRole("alert")).toHaveCount(0);
  expect(reloads).toBe(1);
});

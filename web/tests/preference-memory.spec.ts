import { test, expect } from "@playwright/test";

test("preferences are opt-in, reusable, and independent from trip history", async ({ page }) => {
  await page.goto("/");
  const input = page.getByLabel("偏好与特别要求");
  const panel = page.getByRole("region", { name: "常用偏好" });
  await input.fill("少走路，喜欢自然景观");
  await panel.getByRole("button", { name: "记住偏好" }).click();
  await expect(panel).toContainText("已记住");
  await page.getByRole("button", { name: "保存出行约束" }).click();
  await expect(page.getByText("出行约束已保存", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "开启一段出行" }).click();
  await expect(input).toHaveValue("");
  await page.reload();
  await expect(input).toHaveValue("");
  await panel.getByRole("button", { name: "填入本次" }).click();
  await expect(input).toHaveValue("少走路，喜欢自然景观");
  await expect(page.getByRole("button", { name: "保存出行约束" })).toBeEnabled();
  page.once("dialog", d => d.accept());
  await panel.getByRole("button", { name: "清除记忆" }).click();
  await expect(panel).toContainText("已清除");
  await expect(input).toHaveValue("少走路，喜欢自然景观");
  const list = await (await page.request.get("/api/sessions")).json();
  expect(list.map((s: {constraints: {preferences: string}}) => s.constraints.preferences).sort()).toEqual(["", "少走路，喜欢自然景观"]);
  expect((await (await page.request.get("/api/preferences")).json()).preferences).toBe("");
});

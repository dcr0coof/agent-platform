import { test, expect } from "@playwright/test";
import { readFile } from "node:fs/promises";

test("assistant markdown is readable and inert, export retains source", async ({ page }) => {
  await page.goto("/");
  await expect(page.locator(".trip-item")).toHaveCount(1);
  const [trip] = await (await page.request.get("/api/sessions")).json();
  const session = await (await page.request.get("/api/sessions/" + trip.id)).json();
  const text = "### 预算分配建议（5000 元）\n\n- **Day 1**：天坛\n\n| 项目 | 预算 | 说明 |\n|---|---|---|\n| 交通 | 1300 | 高铁 |\n\n---\n1. 确认时间\n\n<script>alert(1)</script> ![x](https://example.org/t) [a](javascript:alert(1))";
  session.constraints.destination = "北京市";
  session.messages = [{role:"user", content:"**原样**"}, {role:"assistant",content:text}];
  await page.route("**/api/sessions/" + trip.id, route => route.fulfill({json:session}));
  await page.reload();
  const answer = page.locator(".answer-text");
  await expect(answer.locator("h3")).toContainText("预算分配");
  await expect(answer.locator("li strong")).toHaveText("Day 1");
  await expect(answer.locator("td")).toHaveText(["交通","1300","高铁"]);
  await expect(answer.locator("script,img,a")).toHaveCount(0);
  await expect(page.locator(".message.user p")).toHaveText("**原样**");
  await expect(page.locator(".trip-header svg")).toHaveAttribute("data-scene","天坛");
  const download = page.waitForEvent("download");
  await page.getByRole("button",{name:"导出出行记录"}).click();
  expect(await readFile((await (await download).path())!, "utf8")).toContain(text);
  await page.setViewportSize({width:390,height:844});
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBeTruthy();
});

test("landmark follows saved destination and session only", async ({ page }) => {
  await page.goto("/");
  const destination = page.getByLabel("目的地",{exact:true});
  const scene = page.locator(".trip-header svg");
  for (const [city, title] of [["浙江省杭州市","西湖"], ["武汉","黄鹤楼"]]) {
    await destination.fill(city);
    await expect(scene).toHaveCount(0);
    await page.getByRole("button",{name:"保存出行约束"}).click();
    await expect(scene).toHaveAttribute("data-scene", title);
    if (title === "西湖") await page.getByRole("button",{name:"开启一段出行"}).click();
  }
  await page.locator(".trip-item").filter({hasText:"杭州市"}).click();
  await expect(scene).toHaveAttribute("data-scene","西湖");
});

import { readFile } from "node:fs/promises";
import { test, expect } from "@playwright/test";
import { savedTripDays } from "../src/trip-days";
import { blankConstraints } from "../src/api";

test("invalid saved date ranges remain unknown", () => {
  for (const [start, end] of [["2028-02-30","2028-03-01"],["0000-01-01","0000-01-02"],["2028-02-02","2028-02-01"],["","2028-01-01"]])
    expect(savedTripDays({...blankConstraints(),start_date:start,end_date:end})).toContain("待计算");
});

test("saved inclusive days and export exclude drafts", async ({page}) => {
  await page.goto("/");
  const days = page.locator(".saved-days");
  await expect(days).toContainText("待计算");
  for (const [start,end,count] of [["2028-02-28","2028-03-01","3"],["2028-03-01","2028-03-01","1"],["2028-12-31","2029-01-01","2"]]) {
    await page.getByLabel("开始日期",{exact:true}).fill(start);
    await page.getByLabel("结束日期",{exact:true}).fill(end);
    await page.getByRole("button",{name:"保存出行约束"}).click();
    await expect(days).toContainText(count+" 天");
  }
  await page.getByLabel("结束日期",{exact:true}).fill("2029-01-10");
  await expect(days).toContainText("2 天");
  const download = page.waitForEvent("download");
  await page.getByRole("button",{name:"导出出行记录",exact:true}).click();
  expect(await readFile((await (await download).path())!, "utf8")).toContain(await days.innerText());
  await page.setViewportSize({width:390,height:844});
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

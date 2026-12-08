import { readFile } from "node:fs/promises";
import { test, expect } from "@playwright/test";

test("daily budget uses persisted inclusive days and exports the same estimate", async ({page}) => {
 await page.goto("/");
 const share = page.locator(".saved-daily-budget");
 await expect(share).toContainText("待计算");
 for (const [label,value] of [["开始日期","2028-02-28"],["结束日期","2028-03-01"],["出行人数","2"],["总预算（元）","1000"]])
   await page.getByLabel(label,{exact:true}).fill(value);
 await page.getByRole("combobox",{name:/预算包含什么/}).selectOption("local");
 await expect(share).toContainText("待计算");
 await page.getByRole("button",{name:"保存出行约束"}).click();
 await expect(share).toContainText("¥166.67 / 人 / 天（3 天，仅当地活动，不含交通住宿）");
 const saved = await share.innerText();
 await page.getByLabel("总预算（元）",{exact:true}).fill("9000");
 await page.route("**/api/sessions/*", route => route.request().method()==="PUT" ? route.fulfill({status:503,json:{error:"保存失败"}}) : route.continue());
 await page.getByRole("button",{name:"保存出行约束"}).click();
 await expect(page.getByRole("alert")).toContainText("保存失败");
 await expect(share).toHaveText(saved);
 const pending = page.waitForEvent("download");
 await page.getByRole("button",{name:"导出出行记录",exact:true}).click();
 expect(await readFile((await (await pending).path())!,"utf8")).toContain(saved);
 await page.unroute("**/api/sessions/*");
 await page.getByLabel("结束日期",{exact:true}).fill("");
 await page.getByRole("button",{name:"保存出行约束"}).click();
 await expect(share).toContainText("待计算");
});

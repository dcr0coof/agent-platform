import { test, expect } from "@playwright/test";
import { readFile } from "node:fs/promises";

test("weather evidence is paired per turn, escaped, restored and isolated", async ({ page }) => {
  // Reproduce slow first-session creation: navigation is not workspace readiness.
  await page.route("**/api/sessions", async route => {
    if (route.request().method() === "POST") {
      await new Promise(resolve => setTimeout(resolve, 1000));
    }
    await route.continue();
  });
  await page.goto("/");
  await expect(page.locator(".trip-item")).toHaveCount(1);
  const sessions = await (await page.request.get("/api/sessions")).json();
  const id = sessions[0].id;
  const session = await (await page.request.get(`/api/sessions/${id}`)).json();
  const call = (id: string, name: string) => ({ id, type: "function", function: { name, arguments: "{}" } });
  const evidence = "来源：QWeather\n获取时间：2026-09-19T02:00:00Z\n天气未知：日期未覆盖\n<script>window.injected=true</script>";
  session.messages = [
    { role: "user", content: "杭州天气？" },
    { role: "assistant", content: "", tool_calls: [call("w1", "weather"), call("c1", "calculator")] },
    { role: "tool", tool_call_id: "orphan", content: "孤立结果不可显示" },
    { role: "tool", tool_call_id: "c1", content: "非天气结果不可显示" },
    { role: "tool", tool_call_id: "w1", content: evidence },
    { role: "assistant", content: "请求日期天气未知。" },
    { role: "user", content: "新的问题，不查询天气" },
    { role: "tool", tool_call_id: "w1", content: "跨轮旧ID不可显示" },
    { role: "assistant", content: "普通回答。" },
  ];
  await page.route(`**/api/sessions/${id}`, route => route.fulfill({ json: session }));
  await page.reload();
  const cards = page.locator(".weather-evidence");
  await expect(cards).toHaveCount(1);
  await cards.locator("summary").click();
  await expect(cards.locator("pre")).toHaveText(evidence);
  const pendingDownload = page.waitForEvent("download");
  await page.getByRole("button", { name: "导出出行记录" }).click();
  const exported = await pendingDownload;
  const text = await readFile((await exported.path())!, "utf8");
  expect(text).toContain(evidence);
  for (const excluded of ["孤立结果不可显示", "非天气结果不可显示", "跨轮旧ID不可显示"])
    expect(text).not.toContain(excluded);
  await expect(cards.locator("script")).toHaveCount(0);
  expect(await page.evaluate(() => (window as unknown as { injected?: boolean }).injected)).toBeUndefined();
  await expect(page.locator(".message.assistant").last().locator("details")).toHaveCount(0);
  await page.setViewportSize({ width: 390, height: 844 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await page.reload();
  await expect(cards).toHaveCount(1);
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.getByRole("button", { name: "开启一段出行" }).click();
  await expect(cards).toHaveCount(0);
});

test("forecast date coverage distinguishes gaps from range misses in history and export", async ({ page }) => {
  await page.goto("/");
  await expect(page.locator(".trip-item")).toHaveCount(1);
  const [trip] = await (await page.request.get("/api/sessions")).json();
  const session = await (await page.request.get("/api/sessions/" + trip.id)).json();
  const missing = "天气未知：请求日期未被本次预报覆盖，不能用其他日期的天气推断。";
  const record = (day: string, result = missing) => [
    "【3天天气预报】", "来源：QWeather", "Location ID：101210101",
    "获取时间：2028-02-28T00:00:00Z", "预报更新时间：未提供，时间未知",
    "可用预报日期：2028-02-28、2028-03-01", "目的地时区：Asia/Shanghai",
    "获取时目的地日期：2028-02-28", "请求日期：" + day, result,
  ].join("\n");
  const multi = (dates: string[], rows = dates) => [
    ...record("").split("\n").slice(0, 5), "可用预报日期：" + dates.join("、"),
    "目的地时区或当地日期：未知，无法判定活动日期有效性",
    ...rows.map(date => "  " + date + "：晴，10~15°C，风向：东，风力：2级\n    预报降水量：未知"),
  ].join("\n");
  const records = [
    record("2028-02-28", "  2028-02-28：晴，10~15°C，风向：东，风力：2级\n    预报降水量：未知"),
    record("2028-02-29"), record("2028-03-02"),
    record("2028-03-01"), record("2028-02-30"),
    record("2028-02-29").replace("、2028-03-01", "、2028-02-28"),
    multi(["2028-02-28", "2028-03-01"]),
    multi(["2028-02-28", "2028-02-29", "2028-03-01"]),
    multi(["2028-12-31", "2029-01-03"]),
    multi(["2028-02-29"]),
    multi(["2028-02-28", "2028-03-01"], ["2028-02-28"]),
    multi(["2028-02-28"], ["2028-02-29"]),
  ];
  session.messages = [
    { role: "user", content: "核对预报日期" },
    { role: "assistant", content: "", tool_calls: records.map((_, i) =>
      ({ id: "w" + i, type: "function", function: { name: "weather", arguments: "{}" } })) },
    ...records.map((content, i) => ({ role: "tool", tool_call_id: "w" + i, content })),
    { role: "assistant", content: "请查看依据。" },
  ];
  await page.route("**/api/sessions/" + trip.id, route => route.fulfill({ json: session }));
  await page.reload();
  await page.locator(".weather-evidence summary").click();
  const unknown = "预报覆盖情况未知，请核对原始记录。";
  const expected = ["2028-02-28 在本次预报中有记录。", "2028-02-29 天气未知，本次预报缺少这一天。",
    "2028-03-02 天气未知，超出本次预报范围。", unknown, unknown, unknown,
    "2028-02-28 至 2028-03-01 有 2 天预报记录，缺报日期：2028-02-29，天气未知。",
    "2028-02-28 至 2028-03-01 有 3 天预报记录，日期连续。",
    "2028-12-31 至 2029-01-03 有 2 天预报记录，缺报日期：2029-01-01 至 2029-01-02，天气未知。",
    "本次预报仅有 2028-02-29 的记录。", unknown, unknown];
  await expect(page.locator(".forecast-coverage")).toHaveText(expected);
  await expect(page.locator(".weather-evidence pre")).toHaveText(records);
  const pending = page.waitForEvent("download");
  await page.getByRole("button", { name: "导出出行记录" }).click();
  const text = await readFile((await (await pending).path())!, "utf8");
  for (const part of [...expected, ...records]) expect(text).toContain(part);
});

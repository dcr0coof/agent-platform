import { test, expect, type Page } from "@playwright/test";

async function enterMap(page: Page) {
  await page.route("**/api/bootstrap", async route => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...await response.json(), demo:false } });
  });
  await page.goto("/");
  const tab = page.getByRole("tab",{name:"天气预测"});
  await tab.click();
  await expect(page.getByText("尚未选择目的地")).toBeVisible();
  await page.getByRole("button",{name:"前往出行约束"}).click();
  await page.getByLabel("目的地",{exact:true}).fill("北京市");
  await page.getByRole("button",{name:"保存出行约束"}).click();
  await expect(page.getByText("出行约束已保存",{exact:true})).toBeVisible();
  await tab.click();
  await page.getByRole("button",{name:"查看当前及未来 24 小时"}).click();
}

test("city grid: disambiguation, missing data, layers, time and session isolation", async ({page}) => {
  const place = {name:"北京",latitude:39.9,longitude:116.4,admin1:"北京市"};
  await page.route("https://geocoding-api.open-meteo.com/**", route => route.fulfill({json:{
    results:[place,{...place,admin1:"重庆市",latitude:30.7}]
  }}));
  await page.route("https://tile.openstreetmap.org/**", route => route.abort());
  let calls = 0;
  await page.route("https://api.open-meteo.com/**", route => {
    calls++;
    const url = new URL(route.request().url());
    expect(url.searchParams.get("latitude")!.split(",")).toHaveLength(25);
    const now = Math.floor(Date.now()/3600000)*3600;
    const hours = Array.from({length:25},(_,i)=>i);
    const point = {timezone:"Asia/Shanghai",
      current:{time:now, interval:900, temperature_2m:2,precipitation:0,wind_speed_10m:12,wind_direction_10m:90},
      hourly:{time:hours.map(i=>now+i*3600),temperature_2m:hours,precipitation:hours.map(i=>i===6?null:i),
        wind_speed_10m:hours,wind_direction_10m:hours}};
    return route.fulfill({json:Array(25).fill(point)});
  });
  await enterMap(page);
  await page.getByRole("button",{name:"北京 · 北京市",exact:true}).click();
  const pin = page.locator(".pin");
  await expect(pin).toHaveText("2 °C");
  await page.getByRole("button",{name:"风速风向"}).click();
  await expect(pin).toHaveText("12 km/h");
  await expect(page.locator(".weather-map svg path")).toHaveCount(25);
  await expect(page.locator(".weather-panel dl")).toContainText("东风");
  await page.getByRole("button",{name:"降水",exact:true}).click();
  await expect(pin).toHaveText("0 mm");
  await page.getByText("+6h",{exact:true}).click();
  await expect(pin).toHaveText("未知");
  await page.getByText("+24h",{exact:true}).click();
  await expect(pin).toHaveText("24 mm");
  expect(calls).toBe(1);
  await page.setViewportSize({width:390,height:844});
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBeTruthy();
  await page.setViewportSize({width:1440,height:960});
  await page.getByRole("button",{name:"开启一段出行"}).click();
  await page.getByRole("tab",{name:"天气预测"}).click();
  await expect(page.getByText("尚未选择目的地")).toBeVisible();
  await expect(pin).toHaveCount(0);
});

test("failed lookup shows a retry and never invents values", async ({page})=>{
  await page.route("https://geocoding-api.open-meteo.com/**", route => route.fulfill({status:429}));
  await enterMap(page);
  await expect(page.locator(".weather-panel [role=alert]")).toContainText("请求过多");
  await expect(page.getByRole("button",{name:"重新查询"})).toBeVisible();
  await expect(page.locator(".weather-map")).toHaveCount(0);
});

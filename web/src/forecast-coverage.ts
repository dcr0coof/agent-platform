import { calendarDay } from "./trip-days";

// Only summarize the date-specific format emitted by Weather.forecast.
// Never fill gaps between dates or infer the request from today's form.
export function forecastCoverage(raw: string): string | null {
  const lines = raw.trimEnd().split(/\r?\n/);
  if (lines[0] !== "【3天天气预报】" || !lines.some(line => line.startsWith("请求日期："))) return null;
  const unknown = "预报覆盖情况未知，请核对原始记录。";
  const requestIndex = lines[6]?.startsWith("目的地时区：") && lines[7]?.startsWith("获取时目的地日期：")
    ? 8 : lines[6] === "目的地时区或当地日期：未知，无法判定活动日期有效性" ? 7 : -1;
  if (lines[1] !== "来源：QWeather" || !lines[2]?.startsWith("Location ID：") ||
      !lines[3]?.startsWith("获取时间：") || !lines[4]?.startsWith("预报更新时间：") ||
      !lines[5]?.startsWith("可用预报日期：") ||
      !lines[requestIndex]?.startsWith("请求日期：")) return unknown;

  const requested = lines[requestIndex].slice("请求日期：".length);
  const dates = lines[5].slice("可用预报日期：".length).split("、");
  if (!Number.isFinite(calendarDay(requested)) ||
      dates.some((d, i) => !Number.isFinite(calendarDay(d)) || (i > 0 && d <= dates[i - 1]))) return unknown;

  const result = lines.slice(requestIndex + 1);
  if (dates.includes(requested)) {
    if (result.length !== 2 || !result[0].startsWith("  " + requested + "：") ||
        !result[0].includes("°C，风向：") || !result[1].startsWith("    预报降水量：")) return unknown;
    return requested + " 在本次预报中有记录。";
  }
  if (result.length !== 1 || result[0] !== "天气未知：请求日期未被本次预报覆盖，不能用其他日期的天气推断。") return unknown;
  const reason = requested < dates[0] || requested > dates[dates.length - 1] ? "超出本次预报范围" : "本次预报缺少这一天";
  return requested + " 天气未知，" + reason + "。";
}

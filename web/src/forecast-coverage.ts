import { calendarDay } from "./trip-days";

function matchesDay(lines: string[], index: number, date: string): boolean {
  return lines[index]?.startsWith("  " + date + "：") && lines[index].includes("°C，风向：") &&
    lines[index + 1]?.startsWith("    预报降水量：");
}

function summarizeDays(dates: string[]): string {
  if (dates.length === 1) return "本次预报仅有 " + dates[0] + " 的记录。";
  const day = 86400000;
  const format = (ms: number) => new Date(ms).toISOString().slice(0, 10);
  const gaps: string[] = [];
  for (let i = 1; i < dates.length; i++) {
    const first = calendarDay(dates[i - 1]) + day;
    const last = calendarDay(dates[i]) - day;
    // Bound work by the number of records, even for widely separated dates.
    if (first <= last) gaps.push(first === last ? format(first) : format(first) + " 至 " + format(last));
  }
  const span = dates[0] + " 至 " + dates[dates.length - 1];
  return span + " 有 " + dates.length + " 天预报记录，" +
    (gaps.length ? "缺报日期：" + gaps.join("、") + "，天气未知。" : "日期连续。");
}

// Never fill gaps between dates or infer the request from today's form.
export function forecastCoverage(raw: string): string | null {
  const lines = raw.trimEnd().split(/\r?\n/);
  if (lines[0] !== "【3天天气预报】") return null;
  const unknown = "预报覆盖情况未知，请核对原始记录。";
  const bodyIndex = lines[6]?.startsWith("目的地时区：") && lines[7]?.startsWith("获取时目的地日期：")
    ? 8 : lines[6] === "目的地时区或当地日期：未知，无法判定活动日期有效性" ? 7 : -1;
  if (lines[1] !== "来源：QWeather" || !lines[2]?.startsWith("Location ID：") ||
      !lines[3]?.startsWith("获取时间：") || !lines[4]?.startsWith("预报更新时间：") ||
      !lines[5]?.startsWith("可用预报日期：") || bodyIndex < 0) return unknown;

  const dates = lines[5].slice("可用预报日期：".length).split("、");
  if (dates.some((d, i) => !Number.isFinite(calendarDay(d)) || (i > 0 && d <= dates[i - 1]))) return unknown;

  if (!lines[bodyIndex]?.startsWith("请求日期：")) {
    if (lines.length !== bodyIndex + dates.length * 2 ||
        !dates.every((date, i) => matchesDay(lines, bodyIndex + 2 * i, date))) return unknown;
    return summarizeDays(dates);
  }
  const requested = lines[bodyIndex].slice("请求日期：".length);
  if (!Number.isFinite(calendarDay(requested))) return unknown;
  const result = lines.slice(bodyIndex + 1);
  if (dates.includes(requested)) {
    if (result.length !== 2 || !matchesDay(result, 0, requested)) return unknown;
    return requested + " 在本次预报中有记录。";
  }
  if (result.length !== 1 || result[0] !== "天气未知：请求日期未被本次预报覆盖，不能用其他日期的天气推断。") return unknown;
  const reason = requested < dates[0] || requested > dates[dates.length - 1] ? "超出本次预报范围" : "本次预报缺少这一天";
  return requested + " 天气未知，" + reason + "。";
}

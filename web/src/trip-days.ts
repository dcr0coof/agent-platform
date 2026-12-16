import type { Constraints } from "./api";

export function calendarDay(value: string | undefined): number {
  if (!value || !/^\d{4}-\d{2}-\d{2}$/.test(value) || value.startsWith("0000")) return NaN;
  const date = new Date(value + "T00:00:00Z");
  return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === value ? date.getTime() : NaN;
}

export function tripDayCount(saved: Constraints | undefined): number | null {
  const dates = [saved?.start_date, saved?.end_date].map(calendarDay);
  if (!dates.every(Number.isFinite) || dates[1] < dates[0])
    return null;
  return (dates[1] - dates[0]) / 86400000 + 1;
}

export function savedTripDays(saved: Constraints | undefined) {
  const days = tripDayCount(saved);
  return days === null ? "出行天数待计算：请先保存有效的开始和结束日期。"
    : `已保存出行天数：${days} 天（含开始与结束当天）；不代表住宿晚数或已确认行程。`;
}

import type { Constraints } from "./api";
import { tripDayCount } from "./trip-days";

export function savedDailyBudget(saved: Constraints | undefined) {
  const days = tripDayCount(saved);
  if (!saved || !days || !Number.isFinite(saved.budget) || saved.budget <= 0 || !Number.isInteger(saved.travelers) || saved.travelers <= 0)
    return "人均每日预算待计算：请先保存有效日期、总预算和出行人数。";
  const amount = (saved.budget / saved.travelers / days).toLocaleString("zh-CN", {minimumFractionDigits:2, maximumFractionDigits:2});
  const scope = saved.budget_scope === "all" ? "含交通住宿" : saved.budget_scope === "local" ? "仅当地活动，不含交通住宿" : "预算范围待确认";
  return `已保存每日均摊：约 ¥${amount} / 人 / 天（${days} 天，${scope}）。仅为总额除以人数和含首尾天数，不是报价或实际每日花费。`;
}
export function savedBudgetShare(saved: Constraints | undefined) {

  if (!saved || saved.budget <= 0 || saved.travelers <= 0)
    return "人均预算待计算：请先保存总预算和出行人数。";
  const amount = (saved.budget / saved.travelers).toLocaleString("zh-CN", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  const scope = saved.budget_scope === "all" ? "含交通住宿" : saved.budget_scope === "local" ? "仅当地活动，不含交通住宿" : "预算范围待确认";
  return `已保存预算均摊：约 ¥${amount} / 人（${scope}）。仅为总额除以人数，不是报价或可行性结论。`;
}

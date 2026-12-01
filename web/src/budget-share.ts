import type { Constraints } from "./api";
export function savedBudgetShare(saved: Constraints | undefined) {

  if (!saved || saved.budget <= 0 || saved.travelers <= 0)
    return "人均预算待计算：请先保存总预算和出行人数。";
  const amount = (saved.budget / saved.travelers).toLocaleString("zh-CN", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  const scope = saved.budget_scope === "all" ? "含交通住宿" : saved.budget_scope === "local" ? "仅当地活动，不含交通住宿" : "预算范围待确认";
  return `已保存预算均摊：约 ¥${amount} / 人（${scope}）。仅为总额除以人数，不是报价或可行性结论。`;
}

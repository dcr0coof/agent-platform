import { savedBudgetShare, savedDailyBudget } from "./budget-share";
import { savedTripDays } from "./trip-days";
import { forecastCoverage } from "./forecast-coverage";
import type { Session } from "./api";
import { parseGuideEvidence, guideFilters, guideCoverage } from "./guide-evidence";

// Export the same completed messages and paired evidence that the page displays.
export function tripRecord(
  session: Session,
  messages: { role: string; content: string; weatherEvidence: string[]; guideEvidence: string[] }[],
  now = new Date(),
) {
  const c = session.constraints;
  const lines = [
    `行迹 · ${session.title}`,
    `导出时间：${now.toISOString()}`,
    `记录保存时间：${session.updated_at}`,
    "仅含已保存约束和已完成对话；不含未发送消息、未保存修改及失败/取消运行。",
    "历史天气依据不代表当前天气；此记录不是预订凭证或已确认行程。",
    "攻略依据是静态资料的工具记录，不代表实时事实或回答已正确引用；错误与未知信息保留原文。",
    "",
    "=== 已保存出行约束 ===",
    `出发地：${c.origin || "待确认"}`,
    `目的地：${c.destination || "待确认"}`,
    `日期：${c.start_date || "待确认"} 至 ${c.end_date || "待确认"}`,
    `人数：${c.travelers || "待确认"}`,
    `总预算（人民币元）：${c.budget || "待确认"}`,
    `预算范围：${c.budget_scope === "all" ? "全部费用，含交通与住宿" : c.budget_scope === "local" ? "仅当地活动，不含交通住宿" : "待确认"}`,
    savedBudgetShare(c),
    savedDailyBudget(c),
    savedTripDays(c),
    `偏好与要求：${c.preferences || "待确认"}`,
    "",
    "=== 已完成对话 ===",
  ];
  if (!messages.length) lines.push("暂无已完成对话。");
  for (const message of messages) {
    lines.push("", message.role === "user" ? "你：" : "行迹助手：", message.content);
    for (const evidence of message.weatherEvidence) {
      const coverage = forecastCoverage(evidence);
      if (coverage) lines.push("", coverage);
      lines.push("", "天气工具原始依据（可能包含未知或错误信息）：", evidence);
    }
    for (const evidence of message.guideEvidence) {
      const guide = parseGuideEvidence(evidence);
      lines.push("", "攻略依据摘要（静态资料，不代表回答已正确引用）：");
      if (guide) {
        lines.push(`资料：${guide.source}`, `文件版本 SHA-256：${guide.sha256}`, guide.notice);
        const coverage = guideCoverage(guide);
        lines.push(coverage
          ? '筛选后共 ' + coverage.remaining + ' 段，本次展示 ' + guide.matches.length + ' 段，未展示 ' + coverage.omitted + ' 段；数量不代表相关度或资料完整性。'
          : '段落覆盖数量未知：记录缺少有效一致的统计，不能按零处理。');
        const filters = guideFilters(guide);
        if (filters) {
          lines.push(
            '实际检索词（全部匹配）：' + JSON.stringify(filters.query),
            '实际排除词（任一命中即排除整段）：' + (filters.excluded.length ? JSON.stringify(filters.excluded) : '未启用排除'),
          );
        } else {
          lines.push('实际筛选词未知：此记录未提供完整有效的筛选词，不等于未启用排除。');
        }
        if (!guide.matches.length) lines.push("本次查询条件下没有可用段落，不能作为回答依据。");
        for (const passage of guide.matches)
          lines.push(`原文第 ${passage.start_line}–${passage.end_line} 行`, passage.text);
        if (guide.more_matches) lines.push("还有其他命中段落未展示；返回顺序是原文顺序，并非相关度排名。");
      } else {
        lines.push("无法解析攻略证据；来源与行号未知，请查看下方原始结果。");
      }
      lines.push("", "攻略工具原始依据（JSON 中含来源版本与原文行号；异常结果可能缺失）：", evidence);
    }
  }
  const title = session.title.replace(/[<>:"/\\|?*\u0000-\u001f\u007f]/g, "_").slice(0, 40);
  return {
    filename: `行迹-${title || "出行记录"}.txt`,
    text: "\uFEFF" + lines.join("\r\n") + "\r\n",
  };
}
